// Command race fires truly concurrent requests at the places where two
// customers (or one impatient customer) can collide, then checks the final
// state in the service databases.
//
//	go run ./tests/race                       # all scenarios
//	go run ./tests/race -scenario oversell -stock 20 -buyers 200
//
// Local Compose stack only: it needs IDENTITY_DEV_EXPOSE_TOKENS=true, grants
// an admin role and reads results through `docker compose exec <db> psql`
// (like tests/load). Every scenario releases its requests from a barrier so
// they reach the gateway at the same moment.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

var gateway string

type client struct{ http *http.Client }

func newClient() *client {
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{MaxIdleConnsPerHost: 64, IdleConnTimeout: 60 * time.Second}
	return &client{http: &http.Client{Jar: jar, Transport: transport, Timeout: 60 * time.Second}}
}

type response struct {
	status int
	body   []byte
}

func (c *client) do(method, path string, body any, headers map[string]string, out any) (response, error) {
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, gateway+path, reader)
	if err != nil {
		return response{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	r, err := c.http.Do(request)
	if err != nil {
		return response{}, err
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(r.Body)
	if out != nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, out)
	}
	if r.StatusCode >= 300 {
		return response{r.StatusCode, raw}, fmt.Errorf("%s %s -> %d: %s", method, path, r.StatusCode, strings.TrimSpace(string(raw)))
	}
	return response{r.StatusCode, raw}, nil
}

func token() string {
	b := make([]byte, 6)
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

func account(email string) (*client, error) {
	c := newClient()
	password := "RaceTest!" + token()
	var registered struct {
		VerificationToken string `json:"verificationToken"`
	}
	if _, err := c.do("POST", "/v1/auth/register", map[string]string{"email": email, "password": password,
		"firstName": "Race", "lastName": "Tester"}, nil, &registered); err != nil {
		return nil, err
	}
	if registered.VerificationToken == "" {
		return nil, fmt.Errorf("verification token not exposed; set IDENTITY_DEV_EXPOSE_TOKENS=true")
	}
	if _, err := c.do("POST", "/v1/auth/verify-email", map[string]string{"token": registered.VerificationToken}, nil, nil); err != nil {
		return nil, err
	}
	_, err := c.do("POST", "/v1/auth/login", map[string]string{"email": email, "password": password}, nil, nil)
	return c, err
}

func customers(n int) ([]*client, error) {
	out := make([]*client, n)
	errs := make(chan error, n)
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup
	for i := range out {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			c, err := account(fmt.Sprintf("race-%d-%s@race.test", i, token()))
			if err != nil {
				errs <- err
				return
			}
			out[i] = c
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		return nil, err
	}
	return out, nil
}

// psql runs a read query (or an admin role grant) inside a service database.
func psql(service, sql string) (string, error) {
	db := strings.ReplaceAll(service, "-", "_")
	out, err := exec.Command("docker", "compose", "exec", "-T", service+"-db", "psql", "-U", db, "-d", db, "-tA", "-c", sql).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func adminClient() (*client, error) {
	email := "race-admin-" + token() + "@race.test"
	c, err := account(email)
	if err != nil {
		return nil, err
	}
	if out, err := psql("identity", "INSERT INTO user_roles(user_id,role_name) SELECT id,'ADMIN' FROM users WHERE email='"+email+"' ON CONFLICT DO NOTHING"); err != nil {
		return nil, fmt.Errorf("grant admin: %v %s", err, out)
	}
	return c, nil
}

// together runs n functions released at the same instant.
func together(n int, fn func(i int)) {
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	for i := 0; i < n; i++ {
		ready.Add(1)
		done.Add(1)
		go func(i int) {
			defer done.Done()
			ready.Done()
			<-start
			fn(i)
		}(i)
	}
	ready.Wait()
	close(start)
	done.Wait()
}

type quote struct {
	ID            string `json:"id"`
	DiscountMinor int64  `json:"discountMinor"`
}

func placeQuote(c *client, productID, coupon string) (quote, error) {
	key := uuid()
	var q quote
	body := map[string]any{"idempotencyKey": key, "currency": "EUR", "couponCode": coupon,
		"lines": []map[string]any{{"productId": productID, "quantity": 1}}}
	_, err := c.do("POST", "/v1/quotes", body, map[string]string{"Idempotency-Key": key}, &q)
	return q, err
}

func checkout(c *client, quoteID, key string) (string, response, error) {
	var created struct {
		ID string `json:"id"`
	}
	r, err := c.do("POST", "/v1/checkouts", map[string]any{"quoteId": quoteID, "paymentMethod": "COD",
		"contact":  map[string]string{"name": "Race Tester", "email": "race@example.test", "phone": "+38344000000"},
		"delivery": map[string]string{"address": "Rruga Race 1", "city": "Prishtine"}},
		map[string]string{"Idempotency-Key": key}, &created)
	return created.ID, r, err
}

type order struct {
	ID         string `json:"id"`
	CheckoutID string `json:"checkoutId"`
	Status     string `json:"status"`
}

// settledOrders waits until every checkout has an order in a terminal state.
func settledOrders(c *client, checkoutIDs []string) (map[string]order, error) {
	want := map[string]bool{}
	for _, id := range checkoutIDs {
		want[id] = true
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		var orders []order
		if _, err := c.do("GET", "/v1/orders", nil, nil, &orders); err != nil {
			return nil, err
		}
		found := map[string]order{}
		pending := false
		for _, o := range orders {
			if !want[o.CheckoutID] {
				continue
			}
			found[o.CheckoutID] = o
			switch o.Status {
			case "CONFIRMED", "PAID", "FAILED", "CANCELLED", "REFUNDED":
			default:
				pending = true
			}
		}
		if len(found) == len(want) && !pending {
			return found, nil
		}
		time.Sleep(time.Second)
	}
	return nil, fmt.Errorf("orders did not settle within 3 minutes")
}

type result struct {
	name   string
	ok     bool
	detail string
}

// eurProduct returns the n-th EUR product. Scenario 0 (oversell) owns
// product 0; the others share product 1, restocked so stock never limits them.
func eurProduct(admin *client, n int) (string, error) {
	var products []struct {
		ID       string `json:"id"`
		Currency string `json:"currency"`
	}
	if _, err := admin.do("GET", "/v1/products?limit=100", nil, nil, &products); err != nil {
		return "", err
	}
	for _, p := range products {
		if p.Currency == "EUR" {
			if n == 0 {
				return p.ID, nil
			}
			n--
		}
	}
	return "", fmt.Errorf("not enough EUR products in the catalogue")
}

func reservedUnits(product string) (int, error) {
	raw, err := psql("inventory", "SELECT COALESCE((SELECT reserved FROM stock WHERE product_id='"+product+"'),0)")
	if err != nil {
		return 0, fmt.Errorf("%v %s", err, raw)
	}
	return strconv.Atoi(raw)
}

// setAvailable leaves exactly `units` available on top of current reservations.
func setAvailable(admin *client, product string, units int) error {
	reserved, err := reservedUnits(product)
	if err != nil {
		return err
	}
	onHand := min(reserved+units, 1_000_000) // inventory caps on-hand stock at 1,000,000
	_, err = admin.do("PUT", "/v1/stock", map[string]any{"productId": product, "onHandQuantity": onHand}, nil, nil)
	return err
}

func plentiful(admin *client) (string, error) {
	product, err := eurProduct(admin, 1)
	if err != nil {
		return "", err
	}
	return product, setAvailable(admin, product, 100_000)
}

// oversell: N units left, M buyers press "order" at the same instant.
// Exactly N orders may confirm; stock must never go negative.
func oversell(admin *client, stock, buyers int) result {
	name := fmt.Sprintf("oversell: %d units, %d simultaneous buyers", stock, buyers)
	product, err := eurProduct(admin, 0)
	if err != nil {
		return result{name, false, err.Error()}
	}
	// Leave exactly `stock` units available whatever earlier runs reserved,
	// and restock afterwards so other tests (and the storefront) keep working.
	if err := setAvailable(admin, product, stock); err != nil {
		return result{name, false, err.Error()}
	}
	defer func() { _ = setAvailable(admin, product, 100_000) }()
	clients, err := customers(buyers)
	if err != nil {
		return result{name, false, err.Error()}
	}
	quotes := make([]quote, buyers)
	for i, c := range clients {
		if quotes[i], err = placeQuote(c, product, ""); err != nil {
			return result{name, false, err.Error()}
		}
	}
	checkouts := make([]string, buyers)
	together(buyers, func(i int) {
		checkouts[i], _, _ = checkout(clients[i], quotes[i].ID, uuid())
	})
	confirmed, failed, rejected := 0, 0, 0
	for i, c := range clients {
		if checkouts[i] == "" {
			rejected++
			continue
		}
		orders, err := settledOrders(c, []string{checkouts[i]})
		if err != nil {
			return result{name, false, err.Error()}
		}
		switch orders[checkouts[i]].Status {
		case "CONFIRMED", "PAID":
			confirmed++
		default:
			failed++
		}
	}
	after, _ := psql("inventory", "SELECT on_hand||','||reserved||','||available_quantity FROM stock WHERE product_id='"+product+"'")
	parts := strings.Split(after, ",")
	available := -1
	if len(parts) == 3 {
		available, _ = strconv.Atoi(parts[2])
	}
	detail := fmt.Sprintf("confirmed=%d failed=%d rejected-at-checkout=%d stock(on_hand,reserved,available)=%s", confirmed, failed, rejected, after)
	return result{name, confirmed == stock && available == 0, detail}
}

// sameKey: one shopper double-clicks "order" (20 identical requests with one
// idempotency key). Exactly one checkout and one order may exist.
func sameKey(admin *client) result {
	name := "same idempotency key x20"
	product, err := plentiful(admin)
	if err != nil {
		return result{name, false, err.Error()}
	}
	clients, err := customers(1)
	if err != nil {
		return result{name, false, err.Error()}
	}
	q, err := placeQuote(clients[0], product, "")
	if err != nil {
		return result{name, false, err.Error()}
	}
	key := uuid()
	ids := make([]string, 20)
	statuses := make([]int, 20)
	together(20, func(i int) {
		var r response
		ids[i], r, _ = checkout(clients[0], q.ID, key)
		statuses[i] = r.status
	})
	distinct := map[string]bool{}
	codes := map[int]int{}
	for i, id := range ids {
		codes[statuses[i]]++
		if id != "" {
			distinct[id] = true
		}
	}
	time.Sleep(3 * time.Second)
	var orders []order
	_, _ = clients[0].do("GET", "/v1/orders", nil, nil, &orders)
	detail := fmt.Sprintf("distinct checkout ids=%d responses=%v orders=%d", len(distinct), codes, len(orders))
	// Duplicates must get the original response or "in progress" (409),
	// never a 422 claiming the quote is unusable.
	return result{name, len(distinct) == 1 && len(orders) == 1 && codes[422] == 0, detail}
}

// quoteReuse: one quote submitted 10 times at once with different keys (two
// tabs). The quote may be consumed once.
func quoteReuse(admin *client) result {
	name := "one quote, 10 checkouts with different keys"
	product, err := plentiful(admin)
	if err != nil {
		return result{name, false, err.Error()}
	}
	clients, err := customers(1)
	if err != nil {
		return result{name, false, err.Error()}
	}
	q, err := placeQuote(clients[0], product, "")
	if err != nil {
		return result{name, false, err.Error()}
	}
	ids := make([]string, 10)
	codes := make([]int, 10)
	together(10, func(i int) {
		var r response
		ids[i], r, _ = checkout(clients[0], q.ID, uuid())
		codes[i] = r.status
	})
	accepted := 0
	tally := map[int]int{}
	for i, id := range ids {
		tally[codes[i]]++
		if id != "" {
			accepted++
		}
	}
	time.Sleep(3 * time.Second)
	var orders []order
	_, _ = clients[0].do("GET", "/v1/orders", nil, nil, &orders)
	detail := fmt.Sprintf("accepted=%d responses=%v orders=%d", accepted, tally, len(orders))
	return result{name, accepted == 1 && len(orders) == 1, detail}
}

// couponCap: a coupon limited to 3 uses, 25 shoppers redeem it at once.
func couponCap(admin *client) result {
	const limit, shoppers = 3, 25
	name := fmt.Sprintf("coupon limited to %d uses, %d simultaneous shoppers", limit, shoppers)
	product, err := plentiful(admin)
	if err != nil {
		return result{name, false, err.Error()}
	}
	code := "RACE" + strings.ToUpper(token())
	if _, err := admin.do("POST", "/v1/admin/coupons", map[string]any{"code": code, "percentBps": 1000, "maxRedemptions": limit}, nil, nil); err != nil {
		return result{name, false, err.Error()}
	}
	clients, err := customers(shoppers)
	if err != nil {
		return result{name, false, err.Error()}
	}
	quotes := make([]quote, shoppers)
	for i, c := range clients {
		if quotes[i], err = placeQuote(c, product, code); err != nil {
			return result{name, false, err.Error()}
		}
	}
	accepted := make([]bool, shoppers)
	tally := map[int]int{}
	var mu sync.Mutex
	together(shoppers, func(i int) {
		id, r, _ := checkout(clients[i], quotes[i].ID, uuid())
		mu.Lock()
		tally[r.status]++
		accepted[i] = id != ""
		mu.Unlock()
	})
	count := 0
	for _, ok := range accepted {
		if ok {
			count++
		}
	}
	redemptions, _ := psql("pricing", "SELECT redemptions FROM coupons WHERE code='"+code+"'")
	detail := fmt.Sprintf("checkouts with coupon accepted=%d responses=%v redemptions=%s", count, tally, redemptions)
	return result{name, count == limit && redemptions == strconv.Itoa(limit), detail}
}

// cancelRace: an order is cancelled 5 times at once while its saga is still
// running. It must end CANCELLED with its stock reservation released.
func cancelRace(admin *client) result {
	name := "5 simultaneous cancels during the saga"
	product, err := plentiful(admin)
	if err != nil {
		return result{name, false, err.Error()}
	}
	clients, err := customers(1)
	if err != nil {
		return result{name, false, err.Error()}
	}
	q, err := placeQuote(clients[0], product, "")
	if err != nil {
		return result{name, false, err.Error()}
	}
	checkoutID, _, err := checkout(clients[0], q.ID, uuid())
	if err != nil {
		return result{name, false, err.Error()}
	}
	var orderID string
	for deadline := time.Now().Add(30 * time.Second); orderID == "" && time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		var orders []order
		_, _ = clients[0].do("GET", "/v1/orders", nil, nil, &orders)
		for _, o := range orders {
			if o.CheckoutID == checkoutID {
				orderID = o.ID
			}
		}
	}
	if orderID == "" {
		return result{name, false, "order was not created"}
	}
	tally := map[int]int{}
	var mu sync.Mutex
	together(5, func(int) {
		r, _ := clients[0].do("POST", "/v1/orders/"+orderID+"/cancel", map[string]any{}, nil, nil)
		mu.Lock()
		tally[r.status]++
		mu.Unlock()
	})
	settled, err := settledOrders(clients[0], []string{checkoutID})
	if err != nil {
		return result{name, false, err.Error()}
	}
	status := settled[checkoutID].Status
	// Give inventory time to apply the release.
	var reservation string
	for i := 0; i < 20; i++ {
		reservation, _ = psql("inventory", "SELECT COALESCE(string_agg(status,','),'none') FROM reservations WHERE order_id='"+orderID+"'")
		if status != "CANCELLED" || reservation == "RELEASED" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	cancelled := tally[200] > 0
	// A cancelled order must give its stock back, whether the hold was still
	// ACTIVE or already CONFIRMED by a cash-on-delivery authorization.
	ok := tally[200] <= 1 && ((cancelled && status == "CANCELLED" && reservation == "RELEASED") ||
		(!cancelled && status != "CANCELLED"))
	detail := fmt.Sprintf("cancel responses=%v final=%s reservation=%s", tally, status, reservation)
	return result{name, ok, detail}
}

// couponReturn: a one-use coupon spent on an order that then fails (no stock)
// is returned to the pool and works for the next shopper; a once-per-customer
// coupon refuses the same customer's second use. Runs the whole event chain:
// orders -> OrderPlaced(quoteId) / OrderFailed -> pricing.
func couponReturn(admin *client) result {
	name := "coupon use returned when the order fails; per-customer limit"
	product, err := eurProduct(admin, 2)
	if err != nil {
		return result{name, false, err.Error()}
	}
	if err := setAvailable(admin, product, 0); err != nil {
		return result{name, false, err.Error()}
	}
	once := "ONEUSE" + strings.ToUpper(token())
	if _, err := admin.do("POST", "/v1/admin/coupons", map[string]any{"code": once, "percentBps": 1000, "maxRedemptions": 1}, nil, nil); err != nil {
		return result{name, false, err.Error()}
	}
	shoppers, err := customers(3)
	if err != nil {
		return result{name, false, err.Error()}
	}
	q, err := placeQuote(shoppers[0], product, once)
	if err != nil {
		return result{name, false, "first quote: " + err.Error()}
	}
	checkoutID, r, err := checkout(shoppers[0], q.ID, uuid())
	if err != nil || checkoutID == "" {
		return result{name, false, fmt.Sprintf("checkout: %v %d", err, r.status)}
	}
	// The order can fail and the use come back within a second, so check the
	// redemption record (which stays) rather than the counter at this moment.
	if recorded, _ := psql("pricing", "SELECT count(*) FROM coupon_redemptions WHERE quote_id='"+q.ID+"' AND code='"+once+"'"); recorded != "1" {
		return result{name, false, "no redemption recorded at checkout: " + recorded}
	}
	orders, err := settledOrders(shoppers[0], []string{checkoutID})
	if err != nil || orders[checkoutID].Status != "FAILED" {
		return result{name, false, fmt.Sprintf("order did not fail for lack of stock: %v %+v", err, orders[checkoutID])}
	}
	returned := false
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if used, _ := psql("pricing", "SELECT redemptions FROM coupons WHERE code='"+once+"'"); used == "0" {
			returned = true
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !returned {
		return result{name, false, "use not returned within 30 s of the order failing"}
	}
	if _, err := placeQuote(shoppers[1], product, once); err != nil {
		return result{name, false, "returned use not available to the next shopper: " + err.Error()}
	}

	plenty, err := plentiful(admin)
	if err != nil {
		return result{name, false, err.Error()}
	}
	welcome := "WELCOME" + strings.ToUpper(token())
	if _, err := admin.do("POST", "/v1/admin/coupons", map[string]any{"code": welcome, "percentBps": 1000, "maxPerCustomer": 1}, nil, nil); err != nil {
		return result{name, false, err.Error()}
	}
	first, err := placeQuote(shoppers[2], plenty, welcome)
	if err != nil {
		return result{name, false, "per-customer first quote: " + err.Error()}
	}
	if id, r, err := checkout(shoppers[2], first.ID, uuid()); err != nil || id == "" {
		return result{name, false, fmt.Sprintf("per-customer checkout: %v %d", err, r.status)}
	}
	_, secondErr := placeQuote(shoppers[2], plenty, welcome)
	if secondErr == nil || !strings.Contains(secondErr.Error(), "already used") {
		return result{name, false, fmt.Sprintf("second use by the same customer was not refused: %v", secondErr)}
	}
	return result{name, true, "use returned after OrderFailed; next shopper quoted; second use by same customer refused"}
}

func main() {
	flag.StringVar(&gateway, "gateway", "http://127.0.0.1:8080", "gateway base URL")
	scenario := flag.String("scenario", "all", "all | oversell | same-key | quote-reuse | coupon | coupon-return | cancel")
	stock := flag.Int("stock", 5, "units available in the oversell scenario")
	buyers := flag.Int("buyers", 40, "simultaneous buyers in the oversell scenario")
	flag.Parse()

	admin, err := adminClient()
	if err != nil {
		fmt.Fprintln(os.Stderr, "setup:", err)
		os.Exit(2)
	}
	scenarios := []struct {
		key string
		run func() result
	}{
		{"oversell", func() result { return oversell(admin, *stock, *buyers) }},
		{"same-key", func() result { return sameKey(admin) }},
		{"quote-reuse", func() result { return quoteReuse(admin) }},
		{"coupon", func() result { return couponCap(admin) }},
		{"coupon-return", func() result { return couponReturn(admin) }},
		{"cancel", func() result { return cancelRace(admin) }},
	}
	failures := 0
	for _, s := range scenarios {
		if *scenario != "all" && *scenario != s.key {
			continue
		}
		started := time.Now()
		r := s.run()
		verdict := "PASS"
		if !r.ok {
			verdict = "FAIL"
			failures++
		}
		fmt.Printf("%s  %-52s %s (%s)\n", verdict, r.name, r.detail, time.Since(started).Round(time.Second))
	}
	if failures > 0 {
		os.Exit(1)
	}
}
