package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"embed"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
)

//go:embed migrations/*.sql
var migrations embed.FS

type smtpConfig struct {
	host, port, user, password, from string
	requireTLS                       bool
	timeout                          time.Duration
}
type app struct {
	db   *pgxpool.Pool
	smtp smtpConfig
}

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db, err := dbx.NewPool(ctx, required("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err = dbx.Ping(ctx, db); err != nil {
		log.Fatal(err)
	}
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	a := &app{db: db, smtp: loadSMTP()}
	brokers := strings.Split(required("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go consume(ctx, a, brokers)
	go consumeOrderLifecycle(ctx, a, brokers)
	go consumeFulfilmentLifecycle(ctx, a, brokers)
	go consumePaymentLifecycle(ctx, a, brokers)
	go consumeSellerContacts(ctx, a, brokers)
	go consumeFraudAlerts(ctx, a, brokers)
	if a.smtp.enabled() {
		go a.deliver(ctx)
	} else {
		log.Print("SMTP is not configured; email deliveries will remain queued")
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", a.health)
	m.HandleFunc("GET /livez", httpx.Liveness)
	m.HandleFunc("GET /readyz", a.health)
	if err := httpx.Serve(ctx, httpx.NewServer(":8091", httpx.Correlation(principal.Protect(httpx.WithPoolMetrics(m, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
		log.Fatal(err)
	}
}
func loadSMTP() smtpConfig {
	port := os.Getenv("SMTP_PORT")
	if port == "" {
		port = "587"
	}
	timeout := 15 * time.Second
	if raw := os.Getenv("SMTP_TIMEOUT_SECONDS"); raw != "" {
		if seconds, err := strconv.Atoi(raw); err == nil && seconds > 0 && seconds <= 120 {
			timeout = time.Duration(seconds) * time.Second
		}
	}
	return smtpConfig{host: os.Getenv("SMTP_HOST"), port: port, user: os.Getenv("SMTP_USER"), password: os.Getenv("SMTP_PASSWORD"), from: os.Getenv("EMAIL_FROM"), requireTLS: os.Getenv("SMTP_REQUIRE_TLS") != "false", timeout: timeout}
}
func (s smtpConfig) enabled() bool {
	return s.host != "" && s.port != "" && validAddress(s.from)
}
func required(key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	log.Fatalf("%s is required", key)
	return ""
}
func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}
func consume(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.notifications.v1", "notifications-email-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.EmailRequestedData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.EmailRequested {
			return nil
		}
		tx, err := a.db.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		tag, err := tx.Exec(ctx, "INSERT INTO delivered_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", event.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return tx.Commit(ctx)
		}
		_, err = tx.Exec(ctx, "INSERT INTO email_deliveries(event_id,recipient,subject,body,status) VALUES($1,$2,$3,$4,'QUEUED')", event.ID, event.Data.Recipient, event.Data.Subject, event.Data.Body)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		log.Printf("notification consumer stopped: %v", err)
	}
}

const (
	deliveryBatchSize = 50
	deliveryPoll      = 3 * time.Second
)

// deliveryConcurrency is how many SMTP connections send at once
// (EMAIL_DELIVERY_CONCURRENCY, 1-32, default 4). Mail providers limit
// parallel connections per account; raise it only within the provider's limit.
func deliveryConcurrency() int {
	n, err := strconv.Atoi(os.Getenv("EMAIL_DELIVERY_CONCURRENCY"))
	if err != nil || n < 1 {
		return 4
	}
	return min(n, 32)
}

// deliver sends queued email until ctx ends. While batches come back full it
// keeps draining without waiting for the next tick, so a burst of orders does
// not leave confirmation emails queued for minutes.
func (a *app) deliver(ctx context.Context) {
	ticker := time.NewTicker(deliveryPoll)
	defer ticker.Stop()
	for {
		for ctx.Err() == nil {
			claimed, err := a.deliverBatch(ctx)
			if err != nil {
				log.Printf("email delivery batch failed: %v", err)
				break
			}
			if claimed < deliveryBatchSize {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// deliverBatch claims up to deliveryBatchSize due emails and sends them over
// at most deliveryConcurrency() SMTP connections. It returns how many it claimed.
func (a *app) deliverBatch(ctx context.Context) (int, error) {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "UPDATE email_deliveries SET status='FAILED',lease_until=NULL,next_attempt_at=now(),updated_at=now(),last_error='delivery lease expired' WHERE status='SENDING' AND lease_until<now()"); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, "SELECT event_id,recipient,subject,body,attempts FROM email_deliveries WHERE status IN ('QUEUED','FAILED') AND next_attempt_at<=now() AND attempts<5 ORDER BY next_attempt_at FOR UPDATE SKIP LOCKED LIMIT $1", deliveryBatchSize)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type delivery struct {
		id, to, subject, body string
		attempts              int
	}
	batch := []delivery{}
	for rows.Next() {
		var d delivery
		if err := rows.Scan(&d.id, &d.to, &d.subject, &d.body, &d.attempts); err != nil {
			return 0, err
		}
		batch = append(batch, d)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(batch) == 0 {
		return 0, nil
	}
	// Mail to reserved test domains is recorded as SKIPPED instead of sent.
	var ids, skipped []string
	toSend := batch[:0]
	for _, d := range batch {
		if reservedDomain(d.to) {
			skipped = append(skipped, d.id)
			continue
		}
		ids = append(ids, d.id)
		toSend = append(toSend, d)
	}
	claimed := len(batch)
	batch = toSend
	if len(skipped) > 0 {
		if _, err := tx.Exec(ctx, "UPDATE email_deliveries SET status='SKIPPED',lease_until=NULL,last_error='recipient domain is reserved for testing (RFC 2606); not sent',updated_at=now() WHERE event_id = ANY($1)", skipped); err != nil {
			return 0, err
		}
	}
	// A durable SENDING state stops another worker from attempting the same
	// message while SMTP I/O is in progress. An expired lease is recovered
	// at the start of the next batch after a process crash.
	if _, err := tx.Exec(ctx, "UPDATE email_deliveries SET status='SENDING',attempts=attempts+1,lease_until=now()+interval '2 minutes',updated_at=now() WHERE event_id = ANY($1)", ids); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	if len(batch) == 0 {
		return claimed, nil
	}

	errs := make(chan error, len(batch))
	slots := make(chan struct{}, deliveryConcurrency())
	for _, d := range batch {
		slots <- struct{}{}
		go func(d delivery) {
			defer func() { <-slots }()
			err := a.send(ctx, d.id, d.to, d.subject, d.body)
			if err == nil {
				_, err = a.db.Exec(ctx, "UPDATE email_deliveries SET status='SENT',lease_until=NULL,last_error=NULL,updated_at=now() WHERE event_id=$1 AND status='SENDING'", d.id)
			} else {
				nextAttempt := d.attempts + 1
				status := "FAILED"
				delay := time.Duration(1<<min(nextAttempt, 4)) * time.Minute
				if nextAttempt >= 5 {
					status = "DEAD"
				}
				_, err = a.db.Exec(ctx, "UPDATE email_deliveries SET status=$2,lease_until=NULL,last_error=$3,next_attempt_at=now()+$4::interval,updated_at=now() WHERE event_id=$1 AND status='SENDING'", d.id, status, truncate(err.Error(), 500), strconv.Itoa(int(delay.Minutes()))+" minutes")
			}
			errs <- err
		}(d)
	}
	var first error
	for range batch {
		if err := <-errs; err != nil && first == nil {
			first = err
		}
	}
	return claimed, first
}

// reservedDomain reports whether address is in a domain reserved for testing
// and documentation, which never receives mail: the .test, .example, .invalid
// and .localhost TLDs and example.com/.net/.org (RFC 2606, RFC 6761).
func reservedDomain(address string) bool {
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return false
	}
	domain := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(address[at+1:])), ".")
	for _, tld := range []string{"test", "example", "invalid", "localhost"} {
		if domain == tld || strings.HasSuffix(domain, "."+tld) {
			return true
		}
	}
	for _, reserved := range []string{"example.com", "example.net", "example.org"} {
		if domain == reserved || strings.HasSuffix(domain, "."+reserved) {
			return true
		}
	}
	return false
}

func (a *app) send(ctx context.Context, eventID, to, subject, body string) error {
	if !validAddress(a.smtp.from) || !validAddress(to) || !validHeader(subject) || strings.TrimSpace(eventID) == "" {
		return errors.New("invalid email envelope")
	}
	connection, err := (&net.Dialer{Timeout: a.smtp.timeout}).DialContext(ctx, "tcp", net.JoinHostPort(a.smtp.host, a.smtp.port))
	if err != nil {
		return err
	}
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(a.smtp.timeout))
	client, err := smtp.NewClient(connection, a.smtp.host)
	if err != nil {
		return err
	}
	defer client.Quit()
	if supported, _ := client.Extension("STARTTLS"); supported {
		if err = client.StartTLS(&tls.Config{ServerName: a.smtp.host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	} else if a.smtp.requireTLS {
		return errors.New("SMTP server does not support required STARTTLS")
	}
	var auth smtp.Auth
	if a.smtp.user != "" {
		auth = smtp.PlainAuth("", a.smtp.user, a.smtp.password, a.smtp.host)
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err = client.Mail(a.smtp.from); err != nil {
		return err
	}
	if err = client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	message := buildMessage(a.smtp.from, to, subject, body, eventID, time.Now())
	if _, err = writer.Write(message); err != nil {
		_ = writer.Close()
		return err
	}
	return writer.Close()
}

// buildMessage renders an RFC 5322 message. Non-ASCII subjects are encoded
// per RFC 2047 and the UTF-8 body is quoted-printable, so Albanian text
// survives every mail transfer agent.
func buildMessage(from, to, subject, body, eventID string, now time.Time) []byte {
	var encodedBody bytes.Buffer
	qp := quotedprintable.NewWriter(&encodedBody)
	_, _ = qp.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	_ = qp.Close()
	domain := "shopclass.local"
	if at := strings.LastIndex(from, "@"); at >= 0 {
		domain = from[at+1:]
	}
	headers := "From: " + from + "\r\nTo: " + to +
		"\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) +
		"\r\nMessage-ID: <" + messageIDPart(eventID) + "@" + domain + ">" +
		"\r\nDate: " + now.Format(time.RFC1123Z) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n"
	return append([]byte(headers), encodedBody.Bytes()...)
}

// messageIDPart keeps only characters valid in a Message-ID local part.
func messageIDPart(value string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			return r
		}
		return '.'
	}, value)
}

func validAddress(value string) bool {
	parsed, err := mail.ParseAddress(strings.TrimSpace(value))
	return err == nil && parsed.Address == strings.TrimSpace(value) && !strings.ContainsAny(value, "\r\n")
}
func validHeader(value string) bool {
	return strings.TrimSpace(value) != "" && len(value) <= 200 && !strings.ContainsAny(value, "\r\n")
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
