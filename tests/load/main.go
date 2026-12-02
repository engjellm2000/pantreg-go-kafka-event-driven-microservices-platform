// Command load drives realistic traffic through the gateway and reports
// latency percentiles per endpoint plus end-to-end order-saga latency
// (checkout accepted -> order CONFIRMED), and each endpoint's failures
// grouped by reason (status and error message, or network error).
//
// Run it inside the Compose network for traffic beyond what Docker Desktop's
// port forwarding accepts (~500 connections): -gateway http://gateway:8080 and
// ADMIN_GRANT_DATABASE_URL pointing at identity-db.
//
// Local profile requirements: IDENTITY_DEV_EXPOSE_TOKENS=true and high
// GATEWAY_*_LIMIT values (see .env), demo catalogue seeded. The harness makes
// one admin (role granted via `docker compose exec identity-db psql`) to stock
// products.
//
//	go run ./tests/load -scenario all -duration 60s -concurrency 32
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

var gateway string

type stats struct {
	mu        sync.Mutex
	latencies map[string][]time.Duration
	errors    map[string]int
	// failures counts each endpoint's failures by reason (see failureReason).
	failures map[string]map[string]int
}

func newStats() *stats {
	return &stats{latencies: map[string][]time.Duration{}, errors: map[string]int{}, failures: map[string]map[string]int{}}
}

// record counts a request: its latency when err is nil, else its failure
// reason.
func (s *stats) record(name string, d time.Duration, err error) {
	if err != nil {
		s.fail(name, failureReason(err))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latencies[name] = append(s.latencies[name], d)
}

func (s *stats) fail(name, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errors[name]++
	if s.failures[name] == nil {
		s.failures[name] = map[string]int{}
	}
	s.failures[name][reason]++
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	index := int(float64(len(sorted)-1) * p)
	return sorted[index]
}

func (s *stats) report(w io.Writer, elapsed time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := map[string]bool{}
	for name := range s.latencies {
		names[name] = true
	}
	for name := range s.errors {
		names[name] = true
	}
	ordered := make([]string, 0, len(names))
	for name := range names {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)
	fmt.Fprintf(w, "%-22s %8s %8s %9s %9s %9s %7s\n", "endpoint", "ok", "rps", "p50", "p95", "p99", "errors")
	for _, name := range ordered {
		values := append([]time.Duration(nil), s.latencies[name]...)
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		fmt.Fprintf(w, "%-22s %8d %8.1f %9s %9s %9s %7d\n", name, len(values), float64(len(values))/elapsed.Seconds(),
			percentile(values, .5).Round(time.Millisecond), percentile(values, .95).Round(time.Millisecond),
			percentile(values, .99).Round(time.Millisecond), s.errors[name])
	}
	writeFailures(w, s.failures)
}

type client struct {
	http *http.Client
}

func newClient() *client {
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{MaxIdleConns: 512, MaxIdleConnsPerHost: 512, IdleConnTimeout: 60 * time.Second}
	return &client{http: &http.Client{Jar: jar, Transport: transport, Timeout: 30 * time.Second}}
}

func (c *client) do(method, path string, body any, headers map[string]string, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, gateway+path, reader)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	if out != nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, out)
	}
	if response.StatusCode >= 300 {
		return response.StatusCode, &httpError{method: method, path: path, status: response.StatusCode, body: strings.TrimSpace(string(raw))}
	}
	return response.StatusCode, nil
}

func token() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// account registers, verifies and signs in a fresh user.
func account(email string) (*client, string, error) {
	c := newClient()
	password := "LoadTest!" + token()
	var registered struct {
		VerificationToken string `json:"verificationToken"`
	}
	if _, err := c.do("POST", "/v1/auth/register", map[string]string{"email": email, "password": password,
		"firstName": "Load", "lastName": "Tester"}, nil, &registered); err != nil {
		return nil, "", err
	}
	if registered.VerificationToken == "" {
		return nil, "", fmt.Errorf("verification token not exposed; set IDENTITY_DEV_EXPOSE_TOKENS=true")
	}
	if _, err := c.do("POST", "/v1/auth/verify-email", map[string]string{"token": registered.VerificationToken}, nil, nil); err != nil {
		return nil, "", err
	}
	if _, err := c.do("POST", "/v1/auth/login", map[string]string{"email": email, "password": password}, nil, nil); err != nil {
		return nil, "", err
	}
	var me struct {
		ID string `json:"id"`
	}
	_, err := c.do("GET", "/v1/auth/me", nil, nil, &me)
	return c, me.ID, err
}

type product struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
}

func setup(customers int) ([]product, []*client, error) {
	adminEmail := "admin-" + token() + "@load.test"
	admin, _, err := account(adminEmail)
	if err != nil {
		return nil, nil, fmt.Errorf("admin account: %w", err)
	}
	grantSQL := "INSERT INTO user_roles(user_id,role_name) SELECT id,'ADMIN' FROM users WHERE email=$1 ON CONFLICT DO NOTHING"
	if dsn := os.Getenv("ADMIN_GRANT_DATABASE_URL"); dsn != "" {
		// Inside the Compose network (no docker CLI): connect to identity-db directly.
		conn, err := pgx.Connect(context.Background(), dsn)
		if err != nil {
			return nil, nil, fmt.Errorf("grant admin: %w", err)
		}
		_, err = conn.Exec(context.Background(), grantSQL, adminEmail)
		_ = conn.Close(context.Background())
		if err != nil {
			return nil, nil, fmt.Errorf("grant admin: %w", err)
		}
	} else {
		grant := exec.Command("docker", "compose", "exec", "-T", "identity-db", "psql", "-U", "identity", "-d", "identity", "-c",
			strings.Replace(grantSQL, "$1", "'"+adminEmail+"'", 1))
		if out, err := grant.CombinedOutput(); err != nil {
			return nil, nil, fmt.Errorf("grant admin: %v %s", err, out)
		}
	}
	var products []product
	if _, err := admin.do("GET", "/v1/products?limit=100", nil, nil, &products); err != nil || len(products) == 0 {
		return nil, nil, fmt.Errorf("no published products (seed the demo catalogue): %v", err)
	}
	usable := []product{}
	for _, p := range products {
		if p.Currency != "EUR" {
			continue
		}
		if _, err := admin.do("PUT", "/v1/stock", map[string]any{"productId": p.ID, "onHandQuantity": 1_000_000}, nil, nil); err != nil {
			return nil, nil, fmt.Errorf("stock %s: %w", p.ID, err)
		}
		usable = append(usable, p)
	}
	fmt.Printf("setup: %d stocked products\n", len(usable))
	clients := make([]*client, customers)
	var wg sync.WaitGroup
	var failed atomic.Int32
	sem := make(chan struct{}, 16)
	for i := range clients {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			c, _, err := account(fmt.Sprintf("customer-%d-%s@load.test", i, token()))
			if err != nil {
				failed.Add(1)
				fmt.Fprintln(os.Stderr, "customer:", err)
				return
			}
			clients[i] = c
		}(i)
	}
	wg.Wait()
	ready := []*client{}
	for _, c := range clients {
		if c != nil {
			ready = append(ready, c)
		}
	}
	fmt.Printf("setup: %d customers (%d failed)\n", len(ready), failed.Load())
	return usable, ready, nil
}

var searchTerms = []string{"parfum", "telefon", "lattafa", "apple", "çantë", "iphone", "khamrah", "vanilje"}

func browse(c *client, products []product, s *stats, deadline time.Time) {
	for time.Now().Before(deadline) {
		start := time.Now()
		var name, path string
		switch r := mrand.IntN(100); {
		case r < 45:
			name, path = "GET /v1/products", fmt.Sprintf("/v1/products?limit=24&offset=%d", mrand.IntN(4)*24)
		case r < 70:
			name, path = "GET /v1/products/{id}", "/v1/products/"+products[mrand.IntN(len(products))].ID
		case r < 90:
			name, path = "GET /v1/search", "/v1/search?q="+searchTerms[mrand.IntN(len(searchTerms))]+"&limit=24"
		default:
			name, path = "GET /v1/search/suggest", "/v1/search/suggestions?q="+searchTerms[mrand.IntN(len(searchTerms))][:3]
		}
		_, err := c.do("GET", path, nil, nil, nil)
		s.record(name, time.Since(start), err)
	}
}

type pendingOrder struct {
	checkoutID string
	accepted   time.Time
}

// shopper places at most maxOrders orders and records saga latency.
func shopper(c *client, products []product, s *stats, deadline time.Time, maxOrders int, sagaDone *sync.WaitGroup) {
	// The poller tracks each order from the moment it is accepted while the
	// shopper places the next ones, so saga time never includes the shopper's
	// own wait between orders (with -rate that wait is a full round of
	// shoppers).
	accepted := make(chan pendingOrder, maxOrders)
	sagaDone.Add(1)
	go pollSagas(c, s, accepted, sagaDone)
	defer close(accepted)
	for placed := 0; placed < maxOrders && time.Now().Before(deadline); placed++ {
		if checkoutPace != nil {
			select {
			case <-checkoutPace:
			case <-time.After(time.Until(deadline)):
				continue // deadline passed; the loop condition ends it
			}
		}
		key := uuid()
		lines := []map[string]any{{"productId": products[mrand.IntN(len(products))].ID, "quantity": 1}}
		if mrand.IntN(2) == 0 {
			second := products[mrand.IntN(len(products))].ID
			if second != lines[0]["productId"] {
				lines = append(lines, map[string]any{"productId": second, "quantity": 1})
			}
		}
		start := time.Now()
		var quote struct {
			ID string `json:"id"`
		}
		_, err := c.do("POST", "/v1/quotes", map[string]any{"idempotencyKey": key, "currency": "EUR", "lines": lines},
			map[string]string{"Idempotency-Key": key}, &quote)
		s.record("POST /v1/quotes", time.Since(start), err)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		start = time.Now()
		var checkout struct {
			ID string `json:"id"`
		}
		_, err = c.do("POST", "/v1/checkouts", map[string]any{"quoteId": quote.ID, "paymentMethod": "COD",
			"contact":  map[string]string{"name": "Load Tester", "email": "load@example.test", "phone": "+38344000000"},
			"delivery": map[string]string{"address": "Rruga Load 1", "city": "Prishtine"}},
			map[string]string{"Idempotency-Key": key}, &checkout)
		s.record("POST /v1/checkouts", time.Since(start), err)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		accepted <- pendingOrder{checkoutID: checkout.ID, accepted: time.Now()}
	}
}

// pollSagas polls the shopper's orders until every accepted checkout reaches
// a final state, or 3 minutes after it was accepted.
func pollSagas(c *client, s *stats, accepted <-chan pendingOrder, done *sync.WaitGroup) {
	defer done.Done()
	var pending []pendingOrder
	open := true
	for open || len(pending) > 0 {
		if len(pending) == 0 {
			order, ok := <-accepted
			if !ok {
				return
			}
			pending = append(pending, order)
		}
	drain:
		for open {
			select {
			case order, ok := <-accepted:
				if !ok {
					open = false
					break drain
				}
				pending = append(pending, order)
			default:
				break drain
			}
		}
		var orders []struct {
			CheckoutID string `json:"checkoutId"`
			Status     string `json:"status"`
		}
		_, err := c.do("GET", "/v1/orders", nil, nil, &orders)
		if err != nil {
			// A failed poll is retried; count it so the summary shows it.
			s.fail("GET /v1/orders (poll)", failureReason(err))
		}
		if err == nil {
			byCheckout := map[string]string{}
			for _, o := range orders {
				byCheckout[o.CheckoutID] = o.Status
			}
			remaining := pending[:0]
			for _, p := range pending {
				switch byCheckout[p.checkoutID] {
				case "CONFIRMED", "PAID":
					s.record("saga checkout->CONFIRMED", time.Since(p.accepted), nil)
				case "FAILED", "CANCELLED", "PENDING_FRAUD_REVIEW":
					fmt.Fprintf(os.Stderr, "saga ended in %s for checkout %s\n", byCheckout[p.checkoutID], p.checkoutID)
					s.fail("saga checkout->CONFIRMED", "ended "+byCheckout[p.checkoutID])
				default:
					if time.Since(p.accepted) > 3*time.Minute {
						fmt.Fprintf(os.Stderr, "saga timed out for checkout %s\n", p.checkoutID)
						s.fail("saga checkout->CONFIRMED", "not final after 3m")
						continue
					}
					remaining = append(remaining, p)
				}
			}
			pending = remaining
		}
		if len(pending) > 0 {
			time.Sleep(sagaPollInterval)
		}
	}
}

// checkoutPace, when set (-rate), releases one checkout per tick across all
// shoppers, so orders arrive at a steady rate instead of in one burst.
var checkoutPace <-chan time.Time

// sagaPollInterval is how often a shopper refreshes their order list.
var sagaPollInterval = time.Second

func main() {
	flag.StringVar(&gateway, "gateway", "http://127.0.0.1:8080", "gateway base URL")
	scenario := flag.String("scenario", "all", "browse | checkout | all")
	duration := flag.Duration("duration", 60*time.Second, "test duration")
	concurrency := flag.Int("concurrency", 32, "concurrent browse workers")
	customers := flag.Int("customers", 120, "checkout customers (each places up to 3 orders)")
	flag.DurationVar(&sagaPollInterval, "poll", time.Second, "how often each shopper polls GET /v1/orders while waiting for confirmation")
	rate := flag.Float64("rate", 0, "checkouts per second across all shoppers (0 = as fast as possible: every shopper starts at once, a burst)")
	flag.Parse()

	products, shoppers, err := setup(func() int {
		if *scenario == "browse" {
			return 0
		}
		return *customers
	}())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	s := newStats()
	if *rate > 0 {
		ticker := time.NewTicker(time.Duration(float64(time.Second) / *rate))
		defer ticker.Stop()
		checkoutPace = ticker.C
	}
	deadline := time.Now().Add(*duration)
	start := time.Now()
	var workers, sagas sync.WaitGroup
	if *scenario == "browse" || *scenario == "all" {
		for i := 0; i < *concurrency; i++ {
			workers.Add(1)
			go func() { defer workers.Done(); browse(newClient(), products, s, deadline) }()
		}
	}
	if *scenario == "checkout" || *scenario == "all" {
		for _, c := range shoppers {
			workers.Add(1)
			go func(c *client) { defer workers.Done(); shopper(c, products, s, deadline, 3, &sagas) }(c)
		}
	}
	workers.Wait()
	elapsed := time.Since(start)
	sagas.Wait()
	pace := "burst"
	if *rate > 0 {
		pace = strconv.FormatFloat(*rate, 'g', -1, 64) + "/s"
	}
	fmt.Printf("\nscenario=%s duration=%s browse-concurrency=%d customers=%d checkout-rate=%s\n",
		*scenario, elapsed.Round(time.Second), *concurrency, len(shoppers), pace)
	s.report(os.Stdout, elapsed)
}
