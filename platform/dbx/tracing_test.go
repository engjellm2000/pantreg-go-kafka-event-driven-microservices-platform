package dbx

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestStatementName(t *testing.T) {
	for sql, want := range map[string]string{
		"INSERT INTO outbox(id,topic) VALUES($1,$2)":                    "db INSERT outbox",
		"  select id, status\n  from orders where id=$1 FOR UPDATE":     "db SELECT orders",
		`UPDATE "orders" SET status=$2 WHERE id=$1`:                     "db UPDATE orders",
		"DELETE FROM inbox WHERE processed_at < now()":                  "db DELETE inbox",
		"WITH claimed AS (SELECT id FROM outbox) UPDATE outbox SET x=1": "db WITH",
		"SELECT 1":     "db SELECT",
		"BEGIN":        "db BEGIN",
		"":             "db",
		"select now()": "db SELECT",
	} {
		if got := statementName(sql); got != want {
			t.Errorf("statementName(%q) = %q, want %q", sql, got, want)
		}
	}
}

// Statements inside a traced request become child spans with the SQL text
// but not the arguments; statements outside any trace get no span.
func TestQueryTracerSpans(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	tracer := queryTracer{}

	background := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
	tracer.TraceQueryEnd(background, nil, pgx.TraceQueryEndData{})
	if len(recorder.Ended()) != 0 {
		t.Fatal("statement outside a trace produced a span")
	}

	requestCtx, request := tp.Tracer("test").Start(context.Background(), "POST /v1/checkouts")
	ctx := tracer.TraceQueryStart(requestCtx, nil, pgx.TraceQueryStartData{
		SQL: "UPDATE orders SET email=$2 WHERE id=$1", Args: []any{"o1", "buyer@example.test"},
	})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{CommandTag: pgconn.NewCommandTag("UPDATE 1")})
	failed := tracer.TraceQueryStart(requestCtx, nil, pgx.TraceQueryStartData{SQL: "INSERT INTO outbox(id) VALUES($1)"})
	tracer.TraceQueryEnd(failed, nil, pgx.TraceQueryEndData{Err: errors.New("duplicate key")})
	request.End()

	spans := recorder.Ended()
	if len(spans) != 3 {
		t.Fatalf("got %d spans, want 2 statements + request", len(spans))
	}
	update := spans[0]
	if update.Name() != "db UPDATE orders" || update.Parent().SpanID() != request.SpanContext().SpanID() {
		t.Fatalf("update span = %q parent %s", update.Name(), update.Parent().SpanID())
	}
	for _, attr := range update.Attributes() {
		if attr.Value.Emit() == "buyer@example.test" {
			t.Fatal("query argument recorded on span")
		}
		if attr.Key == "db.response.affected_rows" && attr.Value.AsInt64() != 1 {
			t.Fatalf("affected rows = %d", attr.Value.AsInt64())
		}
	}
	if spans[1].Status().Code != codes.Error {
		t.Fatal("failed statement span not marked as error")
	}
}
