package dbx

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/shopclass/commerce/platform/tracing"
)

var dbTracer = tracing.Tracer("github.com/shopclass/commerce/platform/dbx")

// maxStatementLength bounds the SQL text stored on a span.
const maxStatementLength = 2000

// queryTracer records a span per statement and per batch. Only the SQL text
// is recorded, never the arguments (they can hold personal data). Statements
// run outside a traced request or event (outbox relay polls, purges, health
// pings) get no span, so background polling does not flood the trace store.
type queryTracer struct{}

var (
	_ pgx.QueryTracer = queryTracer{}
	_ pgx.BatchTracer = queryTracer{}
)

func (queryTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return startStatementSpan(ctx, conn, statementName(data.SQL), attribute.String("db.query.text", truncate(data.SQL)))
}

func (queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() {
		return
	}
	span.SetAttributes(attribute.Int64("db.response.affected_rows", data.CommandTag.RowsAffected()))
	endStatementSpan(span, data.Err)
}

func (queryTracer) TraceBatchStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceBatchStartData) context.Context {
	size := 0
	if data.Batch != nil {
		size = data.Batch.Len()
	}
	return startStatementSpan(ctx, conn, "db BATCH", attribute.Int("db.operation.batch.size", size))
}

func (queryTracer) TraceBatchQuery(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchQueryData) {
	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() {
		return
	}
	attrs := []attribute.KeyValue{attribute.String("db.query.text", truncate(data.SQL))}
	if data.Err != nil {
		attrs = append(attrs, attribute.String("error.message", data.Err.Error()))
	}
	span.AddEvent(statementName(data.SQL), trace.WithAttributes(attrs...))
}

func (queryTracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchEndData) {
	span := trace.SpanFromContext(ctx)
	if span.IsRecording() {
		endStatementSpan(span, data.Err)
	}
}

func startStatementSpan(ctx context.Context, conn *pgx.Conn, name string, attrs ...attribute.KeyValue) context.Context {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return ctx
	}
	attrs = append(attrs, attribute.String("db.system.name", "postgresql"))
	if conn != nil {
		attrs = append(attrs, attribute.String("db.namespace", conn.Config().Database))
	}
	ctx, _ = dbTracer.Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...))
	return ctx
}

func endStatementSpan(span trace.Span, err error) {
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}

// statementName is "db <OPERATION> <table>", e.g. "db INSERT outbox", from the
// statement's first keyword and the table that follows FROM/INTO/UPDATE.
func statementName(sql string) string {
	words := strings.FieldsFunc(sql, func(r rune) bool {
		return unicode.IsSpace(r) || r == '(' || r == ')' || r == ','
	})
	if len(words) == 0 {
		return "db"
	}
	operation := strings.ToUpper(words[0])
	if operation == "WITH" {
		return "db WITH"
	}
	marker := map[string]string{"SELECT": "FROM", "DELETE": "FROM", "INSERT": "INTO", "UPDATE": "UPDATE"}[operation]
	if marker != "" {
		for i := 0; i+1 < len(words); i++ {
			if strings.EqualFold(words[i], marker) {
				table := strings.Trim(words[i+1], `"`)
				if table != "" && !strings.HasPrefix(table, "$") {
					return "db " + operation + " " + table
				}
				break
			}
		}
	}
	return "db " + operation
}

func truncate(sql string) string {
	sql = strings.TrimSpace(sql)
	if len(sql) > maxStatementLength {
		return sql[:maxStatementLength] + "…"
	}
	return sql
}
