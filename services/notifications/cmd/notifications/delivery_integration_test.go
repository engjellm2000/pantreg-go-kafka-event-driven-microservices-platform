//go:build integration

package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopclass/commerce/platform/testdb"
)

// fakeSMTP accepts mail like a minimal SMTP server, records the peak number
// of simultaneous sessions, and rejects recipients starting with "reject".
type fakeSMTP struct {
	listener  net.Listener
	delay     time.Duration
	active    atomic.Int32
	peak      atomic.Int32
	delivered atomic.Int32
}

func startFakeSMTP(t *testing.T, delay time.Duration) *fakeSMTP {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &fakeSMTP{listener: listener, delay: delay}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go server.session(conn)
		}
	}()
	return server
}

func (s *fakeSMTP) session(conn net.Conn) {
	defer conn.Close()
	now := s.active.Add(1)
	defer s.active.Add(-1)
	for {
		peak := s.peak.Load()
		if now <= peak || s.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	reader := bufio.NewReader(conn)
	reply := func(line string) { _, _ = fmt.Fprintf(conn, "%s\r\n", line) }
	reply("220 fake ESMTP")
	inData := false
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				inData = false
				s.delivered.Add(1)
				reply("250 queued")
			}
			continue
		}
		command := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
			reply("250 fake")
		case strings.HasPrefix(command, "MAIL FROM"):
			reply("250 ok")
		case strings.HasPrefix(command, "RCPT TO"):
			if strings.Contains(strings.ToLower(line), "<reject") {
				reply("550 no such user")
				continue
			}
			reply("250 ok")
		case command == "DATA":
			time.Sleep(s.delay) // a slow provider
			inData = true
			reply("354 go ahead")
		case command == "QUIT":
			reply("221 bye")
			return
		default:
			reply("250 ok")
		}
	}
}

// A backlog larger than one batch is drained in one delivery pass, over
// parallel connections bounded by EMAIL_DELIVERY_CONCURRENCY. Each email ends
// SENT, FAILED with a retry time, or SKIPPED (reserved test domain, never
// handed to SMTP).
func TestDeliveryDrainsBacklogConcurrently(t *testing.T) {
	ctx := context.Background()
	t.Setenv("EMAIL_DELIVERY_CONCURRENCY", "3")
	server := startFakeSMTP(t, 20*time.Millisecond)
	host, port, _ := net.SplitHostPort(server.listener.Addr().String())
	a := &app{db: testdb.New(t, migrations, "migrations"), smtp: smtpConfig{
		host: host, port: port, from: "shop@shopclass-mail.al", requireTLS: false, timeout: 5 * time.Second,
	}}

	const total = deliveryBatchSize + 25
	const skipped = (total + 6) / 10 // i%10 == 3
	for i := 0; i < total; i++ {
		recipient := fmt.Sprintf("buyer%d@shopclass-mail.al", i)
		switch {
		case i == 7:
			recipient = "reject@shopclass-mail.al"
		case i%10 == 3:
			recipient = fmt.Sprintf("load%d@example.test", i) // what load tests use
		}
		if _, err := a.db.Exec(ctx, `INSERT INTO email_deliveries(event_id,recipient,subject,body,status)
			VALUES($1,$2,'Porosia u konfirmua','Faleminderit','QUEUED')`, fmt.Sprintf("evt-%03d", i), recipient); err != nil {
			t.Fatal(err)
		}
	}

	runCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); a.deliver(runCtx) }()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var open int
		if err := a.db.QueryRow(ctx, `SELECT count(*) FROM email_deliveries WHERE status IN ('QUEUED','SENDING')`).Scan(&open); err != nil {
			t.Fatal(err)
		}
		if open == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d emails still open after 20s", open)
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	wg.Wait() // deliver returns once ctx ends

	var sent, failed, skippedRows, skippedAttempts int
	var retryLater bool
	if err := a.db.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE status='SENT'),
		count(*) FILTER (WHERE status='FAILED'),
		count(*) FILTER (WHERE status='SKIPPED' AND recipient LIKE '%@example.test'),
		COALESCE(sum(attempts) FILTER (WHERE status='SKIPPED'), 0),
		bool_and(next_attempt_at > now()) FILTER (WHERE status='FAILED')
		FROM email_deliveries`).Scan(&sent, &failed, &skippedRows, &skippedAttempts, &retryLater); err != nil {
		t.Fatal(err)
	}
	if sent != total-1-skipped || failed != 1 || !retryLater || skippedRows != skipped || skippedAttempts != 0 {
		t.Fatalf("sent=%d failed=%d skipped=%d (attempts %d) retryLater=%v, want %d sent, 1 failed with a later retry, %d skipped without attempts",
			sent, failed, skippedRows, skippedAttempts, retryLater, total-1-skipped, skipped)
	}
	if got := server.delivered.Load(); got != int32(total-1-skipped) {
		t.Fatalf("server received %d messages, want %d (reserved domains must never reach SMTP)", got, total-1-skipped)
	}
	if peak := server.peak.Load(); peak < 2 || peak > 3 {
		t.Fatalf("peak concurrent SMTP sessions = %d, want 2-3 (EMAIL_DELIVERY_CONCURRENCY=3)", peak)
	}
}
