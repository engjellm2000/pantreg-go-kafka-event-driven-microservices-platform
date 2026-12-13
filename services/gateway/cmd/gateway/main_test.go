package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/platform/principal"
)

type testRateLimitStore struct {
	allowed      bool
	remaining    int
	resetSeconds int
	err          error
	key          string
	limit        int
}

func (s *testRateLimitStore) allow(_ context.Context, key string, limit int) (bool, int, int, error) {
	s.key = key
	s.limit = limit
	return s.allowed, s.remaining, s.resetSeconds, s.err
}

type testReadinessChecker struct {
	err              error
	deadlineRequired bool
}

func (c testReadinessChecker) check(ctx context.Context) error {
	if c.deadlineRequired {
		if _, ok := ctx.Deadline(); !ok {
			return errors.New("readiness check has no deadline")
		}
	}
	return c.err
}

func TestGatewayReadinessTracksRateLimiter(t *testing.T) {
	tests := []struct {
		name       string
		checker    testReadinessChecker
		wantStatus int
		wantBody   string
	}{
		{
			name:       "dependency is ready",
			checker:    testReadinessChecker{deadlineRequired: true},
			wantStatus: http.StatusOK,
			wantBody:   `"status":"ok"`,
		},
		{
			name:       "dependency is unavailable",
			checker:    testReadinessChecker{err: errors.New("redis unavailable")},
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `"error":"required dependency unavailable"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
			gatewayReadinessHandler(test.checker)(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			if !strings.Contains(response.Body.String(), test.wantBody) {
				t.Fatalf("body = %q, want it to contain %q", response.Body.String(), test.wantBody)
			}
		})
	}
}

func TestAllowGatewayRequestHandlesRateLimitOutcomes(t *testing.T) {
	tests := []struct {
		name           string
		store          *testRateLimitStore
		wantAllowed    bool
		wantStatus     int
		wantRetryAfter string
		wantRemaining  string
	}{
		{
			name:          "allowed",
			store:         &testRateLimitStore{allowed: true, remaining: 4, resetSeconds: 30},
			wantAllowed:   true,
			wantStatus:    http.StatusOK,
			wantRemaining: "4",
		},
		{
			name:           "over limit",
			store:          &testRateLimitStore{remaining: 0, resetSeconds: 12},
			wantStatus:     http.StatusTooManyRequests,
			wantRetryAfter: "12",
			wantRemaining:  "0",
		},
		{
			name:           "rate limiter unavailable",
			store:          &testRateLimitStore{err: errors.New("redis unavailable")},
			wantStatus:     http.StatusServiceUnavailable,
			wantRetryAfter: "1",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/v1/checkouts", nil)
			allowed := allowGatewayRequest(response, request, test.store, "rate-limit-key", 10)
			if allowed != test.wantAllowed {
				t.Fatalf("allowGatewayRequest() = %v, want %v", allowed, test.wantAllowed)
			}
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			if got := response.Header().Get("Retry-After"); got != test.wantRetryAfter {
				t.Errorf("Retry-After = %q, want %q", got, test.wantRetryAfter)
			}
			if got := response.Header().Get("X-RateLimit-Remaining"); got != test.wantRemaining {
				t.Errorf("X-RateLimit-Remaining = %q, want %q", got, test.wantRemaining)
			}
			if test.store.key != "rate-limit-key" || test.store.limit != 10 {
				t.Errorf("limiter called with key=%q limit=%d", test.store.key, test.store.limit)
			}
		})
	}
}

func TestShouldIntrospectOnlyWhenSessionCookieMayBePresent(t *testing.T) {
	tests := []struct {
		path   string
		cookie string
		want   bool
	}{
		{path: "/v1/products", want: false},
		{path: "/v1/products", cookie: "   ", want: false},
		{path: "/v1/products", cookie: "shopclass_session=opaque", want: true},
		{path: "/v1/auth/me", cookie: "shopclass_session=opaque", want: false},
	}
	for _, test := range tests {
		if got := shouldIntrospect(test.path, test.cookie); got != test.want {
			t.Errorf("shouldIntrospect(%q, %q) = %v, want %v", test.path, test.cookie, got, test.want)
		}
	}
}

func TestMutationOriginValidation(t *testing.T) {
	allowed, err := mutationOrigin("https://shopclass.example")
	if err != nil || allowed != "https://shopclass.example" {
		t.Fatalf("mutationOrigin() = %q, %v", allowed, err)
	}

	tests := []struct {
		name   string
		method string
		cookie string
		origin string
		want   bool
	}{
		{name: "same-origin cookie mutation", method: http.MethodPost, cookie: "shopclass_session=token", origin: "https://shopclass.example", want: true},
		{name: "missing origin server mutation", method: http.MethodPost, cookie: "shopclass_session=token", want: true},
		{name: "cross-origin cookie mutation", method: http.MethodPost, cookie: "shopclass_session=token", origin: "https://evil.example", want: false},
		{name: "malformed origin", method: http.MethodPatch, cookie: "shopclass_session=token", origin: "://bad", want: false},
		{name: "guest mutation without cookie", method: http.MethodPost, origin: "https://evil.example", want: true},
		{name: "cookie read is unaffected", method: http.MethodGet, cookie: "shopclass_session=token", origin: "https://evil.example", want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "/v1/checkouts", nil)
			if test.cookie != "" {
				request.Header.Set("Cookie", test.cookie)
			}
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			if got := validCookieMutationOrigin(request, allowed); got != test.want {
				t.Fatalf("validCookieMutationOrigin() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestBuildGatewayRoutesCreatesReusableProxy(t *testing.T) {
	routes := buildGatewayRoutes([]gatewayRouteSpec{
		{prefix: "/v1/products", target: "http://catalog:8081"},
	}, &http.Transport{}, testSigner(t))
	if len(routes) != 1 {
		t.Fatalf("route count = %d, want 1", len(routes))
	}
	if routes[0].prefix != "/v1/products" || routes[0].proxy == nil {
		t.Fatalf("gateway route was not built correctly: %+v", routes[0])
	}
	if routes[0].proxy.Transport == nil {
		t.Fatal("gateway route proxy does not use the shared transport")
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/products", nil)
	request.Header.Set("X-Gateway-Auth", "browser-supplied")
	request.Header.Set("X-Customer-ID", "user-1")
	request.Header.Set("X-Principal-Role", "ADMIN")
	routes[0].proxy.Director(request)
	if got := request.Header.Get("X-Gateway-Auth"); got != "" {
		t.Fatalf("gateway forwarded its shared secret upstream: %q", got)
	}
	if request.Header.Get("X-Customer-ID") != "" || request.Header.Get("X-Principal-Role") != "" {
		t.Fatal("gateway forwarded raw identity headers upstream")
	}
	verifier, err := principal.NewVerifier(testSigner(t).PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	claims, err := verifier.Verify(request.Header.Get(principal.Header), time.Now())
	if err != nil || claims.Subject != "user-1" || claims.Role != "ADMIN" {
		t.Fatalf("signed principal = %+v, %v", claims, err)
	}
	anonymous := httptest.NewRequest(http.MethodGet, "/v1/products", nil)
	anonymous.Header.Set(principal.Header, "browser-supplied-token")
	routes[0].proxy.Director(anonymous)
	if anonymous.Header.Get(principal.Header) != "" {
		t.Fatal("gateway forwarded a browser-supplied principal token")
	}
	response := &http.Response{Header: http.Header{"X-Correlation-ID": []string{"service-id"}}}
	response.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	response.Header.Set("Tracestate", "vendor=value")
	if err := routes[0].proxy.ModifyResponse(response); err != nil {
		t.Fatalf("ModifyResponse failed: %v", err)
	}
	if len(response.Header.Values("X-Correlation-ID")) != 0 {
		t.Fatal("gateway proxy did not remove downstream correlation response headers")
	}
	if len(response.Header.Values("Traceparent")) != 0 || len(response.Header.Values("Tracestate")) != 0 {
		t.Fatal("gateway proxy did not remove downstream trace response headers")
	}
	recorder := httptest.NewRecorder()
	routes[0].proxy.ErrorHandler(recorder, httptest.NewRequest(http.MethodGet, "/v1/products", nil),
		http.ErrHandlerTimeout)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("gateway proxy error status = %d, want 503", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "upstream service unavailable") {
		t.Fatalf("gateway proxy error body = %q, want upstream service unavailable", recorder.Body.String())
	}
}

func TestGatewayRateLimitScope(t *testing.T) {
	tests := []struct {
		method    string
		path      string
		wantScope string
		want      bool
	}{
		{method: http.MethodPost, path: "/v1/auth/login", wantScope: "auth", want: true},
		{method: http.MethodPost, path: "/v1/auth/lookup", wantScope: "auth", want: true},
		{method: http.MethodPost, path: "/v1/auth/register", wantScope: "auth", want: true},
		{method: http.MethodGet, path: "/v1/auth/oauth/google/start", wantScope: "auth", want: true},
		{method: http.MethodGet, path: "/v1/auth/oauth/apple/callback", wantScope: "auth", want: true},
		{method: http.MethodGet, path: "/v1/auth/oauth/providers", want: false},
		{method: http.MethodGet, path: "/v1/auth/oauth/unknown/start", want: false},
		{method: http.MethodGet, path: "/v1/auth/login", want: false},
		{method: http.MethodGet, path: "/v1/search", wantScope: "search", want: true},
		{method: http.MethodGet, path: "/v1/search/suggestions", wantScope: "search", want: true},
		{method: http.MethodGet, path: "/v1/products", want: false},
		{method: http.MethodPost, path: "/v1/search", want: false},
		{method: http.MethodPost, path: "/v1/quotes", wantScope: "checkout", want: true},
		{method: http.MethodPost, path: "/v1/checkouts", wantScope: "checkout", want: true},
		{method: http.MethodPost, path: "/v1/payments/order-1/raiffeisen-session", wantScope: "checkout", want: true},
		{method: http.MethodPost, path: "/v1/products", want: false},
	}
	for _, test := range tests {
		request := httptest.NewRequest(test.method, test.path, nil)
		scope, _, limited := gatewayRateLimitScope(request)
		if limited != test.want || scope != test.wantScope {
			t.Errorf("gatewayRateLimitScope(%s %s) = (%q, %v), want (%q, %v)", test.method, test.path, scope, limited, test.wantScope, test.want)
		}
	}
}

func TestGatewayRequestBodyLimitCoversMutationMethods(t *testing.T) {
	tests := []struct {
		method string
		want   bool
	}{
		{method: http.MethodPost, want: true},
		{method: http.MethodPut, want: true},
		{method: http.MethodPatch, want: true},
		{method: http.MethodDelete, want: true},
		{method: http.MethodGet},
		{method: http.MethodHead},
		{method: http.MethodOptions},
	}
	for _, test := range tests {
		if got := gatewayRequestMayHaveBody(test.method); got != test.want {
			t.Errorf("gatewayRequestMayHaveBody(%q) = %v, want %v", test.method, got, test.want)
		}
	}
}

func TestGuestCheckoutCustomerIDIsScopedAndStable(t *testing.T) {
	key := "550e8400-e29b-41d4-a716-446655440000"
	newRequest := func(method, path, idempotencyKey string) *http.Request {
		request := httptest.NewRequest(method, path, nil)
		request.Header.Set("Idempotency-Key", idempotencyKey)
		return request
	}

	quoteID := guestCheckoutCustomerID(newRequest(http.MethodPost, "/v1/quotes", key), "gateway-secret")
	checkoutID := guestCheckoutCustomerID(newRequest(http.MethodPost, "/v1/checkouts", key), "gateway-secret")
	orderListID := guestCheckoutCustomerID(newRequest(http.MethodGet, "/v1/orders", key), "gateway-secret")
	if quoteID == "" || quoteID != checkoutID || quoteID != orderListID {
		t.Fatalf("guest identity differs across checkout requests: quote=%q checkout=%q orders=%q", quoteID, checkoutID, orderListID)
	}
	if !strings.HasPrefix(quoteID, "guest-") {
		t.Fatalf("guest identity has no guest namespace: %q", quoteID)
	}
	if quoteID == guestCheckoutCustomerID(newRequest(http.MethodPost, "/v1/quotes", key), "different-secret") {
		t.Fatal("guest identity should be bound to the gateway secret")
	}
	if quoteID == guestCheckoutCustomerID(newRequest(http.MethodPost, "/v1/quotes", "550e8400-e29b-41d4-a716-446655440001"), "gateway-secret") {
		t.Fatal("different idempotency keys should produce different guest identities")
	}
}

func TestGuestCheckoutCustomerIDRejectsInvalidOrUnrelatedRequests(t *testing.T) {
	tests := []struct {
		method string
		path   string
		key    string
		secret string
	}{
		{method: http.MethodPost, path: "/v1/quotes", key: "not-a-uuid", secret: "gateway-secret"},
		{method: http.MethodPost, path: "/v1/quotes", key: "550e8400-e29b-41d4-a716-446655440000"},
		{method: http.MethodGet, path: "/v1/quotes", key: "550e8400-e29b-41d4-a716-446655440000", secret: "gateway-secret"},
		{method: http.MethodGet, path: "/v1/orders/123", key: "550e8400-e29b-41d4-a716-446655440000", secret: "gateway-secret"},
		{method: http.MethodPost, path: "/v1/products", key: "550e8400-e29b-41d4-a716-446655440000", secret: "gateway-secret"},
	}

	for _, test := range tests {
		request := httptest.NewRequest(test.method, test.path, nil)
		if test.key != "" {
			request.Header.Set("Idempotency-Key", test.key)
		}
		if got := guestCheckoutCustomerID(request, test.secret); got != "" {
			t.Errorf("guestCheckoutCustomerID(%s %s) = %q, want empty", test.method, test.path, got)
		}
	}
}

func TestVerifiedCustomerEmailIsScopedToEmailRoutes(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{path: "/v1/stock-alerts", want: "verified@example.com"},
		{path: "/v1/stock-alerts/product-1", want: "verified@example.com"},
		{path: "/v1/stock/product-1"},
		{path: "/v1/products/product-1"},
		{path: "/v1/stock-alerts-extra"},
		{path: "/v1/wishlists", want: "verified@example.com"},
		{path: "/v1/wishlists/product-1", want: "verified@example.com"},
		{path: "/v1/carts/saved", want: "verified@example.com"},
		{path: "/v1/carts/cart-1"},
		{path: "/v1/carts/savedx"},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			request.Header.Set("X-Customer-Email", "attacker@example.com")
			setVerifiedCustomerEmail(request, "verified@example.com")
			if got := request.Header.Get("X-Customer-Email"); got != test.want {
				t.Fatalf("X-Customer-Email = %q, want %q", got, test.want)
			}
		})
	}
}

func TestGatewayClientIdentityTrustsForwardedForOnlyFromConfiguredProxy(t *testing.T) {
	proxies, err := parseTrustedProxyCIDRs("10.0.0.0/8, 2001:db8:ffff::/48")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		remoteAddr string
		forwarded  string
		want       string
	}{
		{
			name:       "untrusted peer cannot spoof forwarded address",
			remoteAddr: "192.0.2.10:4321",
			forwarded:  "203.0.113.77",
			want:       "ip:192.0.2.10",
		},
		{
			name:       "trusted proxy forwards client address",
			remoteAddr: "10.0.0.2:8080",
			forwarded:  "198.51.100.10",
			want:       "ip:198.51.100.10",
		},
		{
			name:       "chain selects nearest untrusted address",
			remoteAddr: "10.0.0.2:8080",
			forwarded:  "203.0.113.77, 198.51.100.10, 10.0.0.3",
			want:       "ip:198.51.100.10",
		},
		{
			name:       "malformed forwarded chain falls back to proxy",
			remoteAddr: "10.0.0.2:8080",
			forwarded:  "198.51.100.10, invalid",
			want:       "ip:10.0.0.2",
		},
		{
			name:       "ipv6 peer",
			remoteAddr: "[2001:db8::1]:4321",
			want:       "ip:2001:db8::1",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/checkouts", nil)
			request.RemoteAddr = test.remoteAddr
			if test.forwarded != "" {
				request.Header.Set("X-Forwarded-For", test.forwarded)
			}
			if got := gatewayClientIdentity(request, proxies); got != test.want {
				t.Fatalf("gatewayClientIdentity = %q, want %q", got, test.want)
			}
		})
	}
}

func TestParseTrustedProxyCIDRsRejectsInvalidEntries(t *testing.T) {
	if _, err := parseTrustedProxyCIDRs("10.0.0.0/8, not-a-cidr"); err == nil {
		t.Fatal("expected malformed trusted proxy CIDR to fail configuration")
	}
}

func testSigner(t *testing.T) *principal.Signer {
	t.Helper()
	signer, err := principal.NewSigner(principal.DevelopmentSeed)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestLoginAccountKeyNormalisesEmail(t *testing.T) {
	first := loginAccountKey([]byte(`{"email":" Victim@Example.test ","password":"x"}`))
	second := loginAccountKey([]byte(`{"email":"victim@example.test","password":"y"}`))
	if first == "" || first != second {
		t.Fatalf("login keys differ for the same account: %q %q", first, second)
	}
	if strings.Contains(first, "victim") {
		t.Fatal("login key must not contain the email address")
	}
	if loginAccountKey([]byte(`not json`)) != "" || loginAccountKey([]byte(`{"email":""}`)) != "" {
		t.Fatal("invalid login bodies must not produce a key")
	}
}

func TestPrincipalCacheExpiresAndEvicts(t *testing.T) {
	now := time.Unix(1000, 0)
	cache := newPrincipalCache(5*time.Second, 2)
	cache.now = func() time.Time { return now }
	request := httptest.NewRequest(http.MethodGet, "/v1/orders", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "token-a"})
	key, ok := sessionKey(request)
	if !ok {
		t.Fatal("session cookie not found")
	}
	cache.put(key, introspectedPrincipal{})
	if _, hit := cache.get(key); hit {
		t.Fatal("anonymous results must not be cached")
	}
	cache.put(key, introspectedPrincipal{CustomerID: "c1", PrincipalRole: "CUSTOMER"})
	if got, hit := cache.get(key); !hit || got.CustomerID != "c1" {
		t.Fatalf("cache miss after put: %+v", got)
	}
	now = now.Add(5 * time.Second)
	if _, hit := cache.get(key); hit {
		t.Fatal("entry served after TTL")
	}
	cache.put(key, introspectedPrincipal{CustomerID: "c1"})
	logout := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	if !evictsSession(logout) || evictsSession(request) {
		t.Fatal("evictsSession classification wrong")
	}
	cache.evict(key)
	if _, hit := cache.get(key); hit {
		t.Fatal("entry served after eviction")
	}
	for i := 0; i < 5; i++ { // bounded size
		cache.put([32]byte{byte(i)}, introspectedPrincipal{CustomerID: "x"})
	}
	if len(cache.entries) > 2 {
		t.Fatalf("cache grew past max entries: %d", len(cache.entries))
	}
}

// Checkout must not be cut off by the 5s default: the gateway answered 503
// while checkout still committed, so customers were told a placed order failed.
func TestCheckoutUsesSlowUpstreamBudget(t *testing.T) {
	for prefix, want := range map[string]bool{
		"/v1/checkouts": true,
		"/v1/payments":  true,
		"/v1/products":  false,
		"/v1/quotes":    false,
	} {
		if got := slowUpstreamRoute(prefix); got != want {
			t.Errorf("slowUpstreamRoute(%q) = %v, want %v", prefix, got, want)
		}
	}
}

func TestPhotoUploadsGetALargerBodyLimit(t *testing.T) {
	if gatewayBodyLimit("/v1/seller/media") != 4<<20 || gatewayBodyLimit("/v1/reviews/media") != 4<<20 ||
		gatewayBodyLimit("/v1/products") != 1<<20 || gatewayBodyLimit("/v1/seller/media/x") != 1<<20 || gatewayBodyLimit("/v1/reviews") != 1<<20 {
		t.Fatal("only photo uploads may send up to 4 MiB")
	}
}

func TestProductInteractionsAreRateLimited(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/v1/analytics/interactions", nil)
	if scope, limit, limited := gatewayRateLimitScope(request); !limited || scope != "interactions" || limit != interactionRateLimit {
		t.Fatalf("gatewayRateLimitScope = %q, %d, %v; want interactions limited to %d", scope, limit, limited, interactionRateLimit)
	}
}

func TestAdminRoutesReceiveStaffEmail(t *testing.T) {
	for path, want := range map[string]string{
		"/v1/admin/payouts/p1/paid": "staff@example.com",
		"/v1/admin/orders":          "staff@example.com",
		"/v1/adminx":                "",
		"/v1/orders":                "",
	} {
		request := httptest.NewRequest(http.MethodPost, path, nil)
		setVerifiedCustomerEmail(request, "staff@example.com")
		if got := request.Header.Get("X-Customer-Email"); got != want {
			t.Errorf("%s: X-Customer-Email = %q, want %q", path, got, want)
		}
	}
}

func TestAdminConsoleRoutes(t *testing.T) {
	for path, want := range map[string]string{
		"/v1/admin/orders":            "http://orders:8083",
		"/v1/admin/orders/summary":    "http://orders:8083",
		"/v1/admin/payouts/p1/cancel": "http://settlements:8098",
		"/v1/admin/audit":             "http://analytics:8087",
		"/v1/orders/o1":               "http://orders:8083",
		"/v1/admin/sellers/s1":        "http://sellers:8093",
		"/v1/seller/payout-account":   "http://sellers:8093",
		"/v1/seller/terms":            "http://sellers:8093",
		"/v1/nothing":                 "",
	} {
		if got := targetFor(routeTable(), path); got != want {
			t.Errorf("%s routes to %q, want %q", path, got, want)
		}
	}
}
