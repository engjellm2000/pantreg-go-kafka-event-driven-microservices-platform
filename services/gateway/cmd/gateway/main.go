package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/principal"
)

const maxGatewayBodyBytes = 1 << 20

// Photo uploads (already resized WebP) may be larger than other requests:
// sellers' product photos and buyers' review photos.
const maxPhotoUploadBytes = 4 << 20

func gatewayBodyLimit(path string) int64 {
	if path == "/v1/seller/media" || path == "/v1/reviews/media" {
		return maxPhotoUploadBytes
	}
	return maxGatewayBodyBytes
}

const gatewayRateWindow = time.Minute

// interactionRateLimit caps product view and add-to-cart signals per client a minute.
const interactionRateLimit = 60

var guestCheckoutKeyPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

var gatewayRateScript = redis.NewScript(`
local count = redis.call("INCR", KEYS[1])
if count == 1 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
local pttl = redis.call("PTTL", KEYS[1])
return {count, pttl}
`)

type gatewayRateLimiter struct {
	client *redis.Client
}

type rateLimitStore interface {
	allow(ctx context.Context, key string, limit int) (bool, int, int, error)
}

type readinessChecker interface {
	check(ctx context.Context) error
}

func (l *gatewayRateLimiter) check(ctx context.Context) error {
	return l.client.Ping(ctx).Err()
}

func (l *gatewayRateLimiter) allow(ctx context.Context, key string, limit int) (allowed bool, remaining int, resetSeconds int, err error) {
	windowMilliseconds := gatewayRateWindow.Milliseconds()
	result, err := gatewayRateScript.Run(ctx, l.client, []string{key}, windowMilliseconds).Int64Slice()
	if err != nil {
		return false, 0, 0, err
	}
	if len(result) != 2 {
		return false, 0, 0, fmt.Errorf("unexpected rate limiter response: got %d values", len(result))
	}
	count, ttlMilliseconds := result[0], result[1]
	resetSeconds = 0
	if ttlMilliseconds > 0 {
		resetSeconds = int((ttlMilliseconds + 999) / 1000)
	}
	remaining = limit - int(count)
	if remaining < 0 {
		remaining = 0
	}
	return count <= int64(limit), remaining, resetSeconds, nil
}

func allowGatewayRequest(w http.ResponseWriter, r *http.Request, limiter rateLimitStore, key string, limit int) bool {
	allowed, remaining, resetSeconds, err := limiter.allow(r.Context(), key, limit)
	if err != nil {
		log.Printf("gateway rate limiter unavailable; blocking request: %v", err)
		w.Header().Set("Retry-After", "1")
		httpx.Error(w, http.StatusServiceUnavailable, "rate limiting temporarily unavailable")
		return false
	}

	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
	w.Header().Set("X-RateLimit-Reset", strconv.Itoa(resetSeconds))
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(resetSeconds))
		httpx.Error(w, http.StatusTooManyRequests, "too many requests")
		return false
	}
	return true
}

func gatewayReadinessHandler(checker readinessChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if err := checker.check(ctx); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "required dependency unavailable")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

type gatewayRoute struct {
	prefix string
	proxy  *httputil.ReverseProxy
}

type gatewayRouteSpec struct {
	prefix string
	target string
}

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()

	trustedProxies, err := parseTrustedProxyCIDRs(os.Getenv("GATEWAY_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		log.Fatal(err)
	}

	routeSpecs := routeTable()
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          1024,
		MaxIdleConnsPerHost:   128,
		MaxConnsPerHost:       512,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   2 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
	}
	appPublicURLForKeys := envOr("APP_PUBLIC_URL", "")
	signer, err := principal.SignerFromEnv(strings.HasPrefix(strings.ToLower(appPublicURLForKeys), "https://"))
	if err != nil {
		log.Fatalf("PRINCIPAL_SIGNING_KEY: %v", err)
	}
	// Payment session/refund routes call the bank (several sequential calls)
	// and the OAuth callback exchanges a code with the identity provider; they
	// need longer than ordinary routes. Checkout gets the same budget: cutting
	// it off at 5s under load answered 503 while the checkout still committed,
	// so customers were told an order failed that was in fact placed. The
	// server WriteTimeout is 30s.
	slowTransport := transport.Clone()
	slowTransport.ResponseHeaderTimeout = 25 * time.Second
	// Upstream calls carry the trace context and record a client span each.
	routes := buildGatewayRoutes(routeSpecs, httpx.TracingTransport(transport), signer)
	for i := range routes {
		if slowUpstreamRoute(routes[i].prefix) {
			routes[i].proxy.Transport = httpx.TracingTransport(slowTransport)
		}
	}
	identityClient := &http.Client{Transport: httpx.TracingTransport(transport), Timeout: 2 * time.Second}
	identityURL := os.Getenv("IDENTITY_URL")
	identitySecret := os.Getenv("AUTH_GATEWAY_SECRET")
	if identityURL == "" || identitySecret == "" {
		log.Fatal("IDENTITY_URL and AUTH_GATEWAY_SECRET are required")
	}
	cacheTTL, err := time.ParseDuration(envOr("GATEWAY_SESSION_CACHE_TTL", "5s"))
	if err != nil || cacheTTL < 0 || cacheTTL > time.Minute {
		log.Fatal("GATEWAY_SESSION_CACHE_TTL must be a duration between 0s and 1m")
	}
	principals := newPrincipalCache(cacheTTL, 100_000)
	appPublicURL := envOr("APP_PUBLIC_URL", "")
	allowedMutationOrigin, err := mutationOrigin(appPublicURL)
	if err != nil {
		log.Fatalf("invalid APP_PUBLIC_URL: %v", err)
	}
	redisOptions, err := redis.ParseURL(envOr("GATEWAY_REDIS_URL", "redis://redis:6379/0"))
	if err != nil {
		log.Fatalf("invalid GATEWAY_REDIS_URL: %v", err)
	}
	rateRedis := redis.NewClient(redisOptions)
	defer rateRedis.Close()
	rateLimiter := &gatewayRateLimiter{client: rateRedis}
	authLimit, err := positiveEnvInt("GATEWAY_AUTH_LIMIT", 10)
	if err != nil {
		log.Fatal(err)
	}
	checkoutLimit, err := positiveEnvInt("GATEWAY_CHECKOUT_LIMIT", 20)
	if err != nil {
		log.Fatal(err)
	}
	searchLimit, err := positiveEnvInt("GATEWAY_SEARCH_LIMIT", 120)
	if err != nil {
		log.Fatal(err)
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", httpx.Liveness)
	m.HandleFunc("GET /livez", httpx.Liveness)
	m.Handle("GET /readyz", gatewayReadinessHandler(rateLimiter))
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Never trust browser-supplied identity headers. Use a verified session,
		// or derive an opaque guest identity for the checkout flow.
		r.Header.Del("X-Customer-ID")
		r.Header.Del("X-Principal-Role")
		r.Header.Del("X-Customer-Email")
		r.Header.Del(principal.Header)
		hasPrincipal := false
		if key, ok := sessionKey(r); ok && evictsSession(r) {
			principals.evict(key)
		}
		if shouldIntrospect(r.URL.Path, r.Header.Get("Cookie")) {
			resolved, cached := introspectedPrincipal{}, false
			key, hasSession := sessionKey(r)
			if hasSession {
				resolved, cached = principals.get(key)
			}
			if !cached {
				resolved = authenticatedPrincipal(r, identityClient, identityURL, identitySecret)
				if hasSession {
					principals.put(key, resolved)
				}
			}
			if resolved.CustomerID != "" {
				r.Header.Set("X-Customer-ID", resolved.CustomerID)
				r.Header.Set("X-Principal-Role", resolved.PrincipalRole)
				setVerifiedCustomerEmail(r, resolved.Email)
				hasPrincipal = true
			}
		}
		if !hasPrincipal {
			if customerID := guestCheckoutCustomerID(r, identitySecret); customerID != "" {
				r.Header.Set("X-Customer-ID", customerID)
			}
		}
		if !validCookieMutationOrigin(r, allowedMutationOrigin) {
			httpx.Error(w, http.StatusForbidden, "cross-site mutation rejected")
			return
		}
		if scope, limit, limited := gatewayRateLimitScope(r); limited {
			identity := gatewayClientIdentity(r, trustedProxies)
			if scope == "checkout" {
				if customerID := r.Header.Get("X-Customer-ID"); customerID != "" && !strings.HasPrefix(customerID, "guest-") {
					identity = "principal:" + customerID
				}
				limit = checkoutLimit
			}
			if scope == "auth" {
				limit = authLimit
			}
			if scope == "search" {
				limit = searchLimit
			}
			if !allowGatewayRequest(w, r, rateLimiter, "shopclass:ratelimit:"+scope+":"+identity, limit) {
				return
			}
		}
		if gatewayRequestMayHaveBody(r.Method) {
			r.Body = http.MaxBytesReader(w, r.Body, gatewayBodyLimit(r.URL.Path))
			body, err := io.ReadAll(r.Body)
			if err != nil {
				if _, ok := err.(*http.MaxBytesError); ok {
					httpx.Error(w, http.StatusRequestEntityTooLarge, "request body is too large")
					return
				}
				httpx.Error(w, 400, "could not read request body")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
			r.GetBody = func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(body)), nil
			}
			// Per-account limit: IP limits alone do not stop credential
			// stuffing from many addresses against one account.
			if r.Method == http.MethodPost && r.URL.Path == "/v1/auth/login" {
				if account := loginAccountKey(body); account != "" &&
					!allowGatewayRequest(w, r, rateLimiter, "shopclass:ratelimit:auth-account:"+account, authLimit) {
					return
				}
			}
		}
		for _, route := range routes {
			if routeMatches(route.prefix, r.URL.Path) {
				httpx.SetMetricRoute(r, route.prefix)
				route.proxy.ServeHTTP(w, r)
				return
			}
		}
		httpx.SetMetricRoute(r, "unmatched")
		httpx.Error(w, 404, "route not found")
	})
	metrics := httpx.WithMetrics(m, os.Getenv("METRICS_TOKEN"))
	if err := httpx.Serve(ctx, httpx.NewServer(":8080", httpx.Correlation(metrics))); err != nil {
		log.Fatal(err)
	}
}

func slowUpstreamRoute(prefix string) bool {
	switch prefix {
	case "/v1/payments", "/v1/admin/payments", "/v1/provider-webhooks", "/v1/auth", "/v1/checkouts":
		return true
	default:
		return false
	}
}

func shouldIntrospect(path, cookie string) bool {
	return !strings.HasPrefix(path, "/v1/auth") && strings.TrimSpace(cookie) != ""
}

func guestCheckoutCustomerID(r *http.Request, secret string) string {
	if secret == "" || !guestCheckoutIdentityRoute(r.Method, r.URL.Path) {
		return ""
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if !guestCheckoutKeyPattern.MatchString(key) {
		return ""
	}

	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("shopclass:guest-checkout:v1:" + strings.ToLower(key)))
	return "guest-" + hex.EncodeToString(mac.Sum(nil))
}

func guestCheckoutIdentityRoute(method, path string) bool {
	switch {
	case method == http.MethodPost && (path == "/v1/quotes" || path == "/v1/checkouts"):
		return true
	case method == http.MethodGet && path == "/v1/orders":
		return true
	case method == http.MethodPost &&
		strings.HasPrefix(path, "/v1/payments/") &&
		strings.HasSuffix(path, "/raiffeisen-session"):
		return true
	default:
		return false
	}
}

func gatewayRateLimitScope(r *http.Request) (scope string, limit int, limited bool) {
	if r.Method == http.MethodGet {
		if isOAuthRateLimitedPath(r.URL.Path) {
			return "auth", 0, true
		}
		switch r.URL.Path {
		case "/v1/search", "/v1/search/suggestions":
			return "search", 0, true
		default:
			return "", 0, false
		}
	}
	if r.Method != http.MethodPost {
		return "", 0, false
	}
	switch r.URL.Path {
	case "/v1/auth/login", "/v1/auth/lookup", "/v1/auth/register", "/v1/auth/verify-email", "/v1/auth/verify-email/resend",
		"/v1/auth/password/forgot", "/v1/auth/password/reset", "/v1/auth/mfa/enable", "/v1/auth/mfa/disable":
		return "auth", 0, true
	case "/v1/quotes", "/v1/checkouts":
		return "checkout", 0, true
	case "/v1/analytics/interactions":
		// Public view and add-to-cart counters for seller statistics; the
		// storefront sends each at most once per session and product.
		return "interactions", interactionRateLimit, true
	default:
		if strings.HasPrefix(r.URL.Path, "/v1/payments/") && strings.HasSuffix(r.URL.Path, "/raiffeisen-session") {
			return "checkout", 0, true
		}
		return "", 0, false
	}
}

func isOAuthRateLimitedPath(path string) bool {
	for _, provider := range []string{"google", "facebook", "apple"} {
		if path == "/v1/auth/oauth/"+provider+"/start" || path == "/v1/auth/oauth/"+provider+"/callback" {
			return true
		}
	}
	return false
}

func gatewayRequestMayHaveBody(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func gatewayClientIdentity(r *http.Request, trustedProxies []*net.IPNet) string {
	peerIP := requestIP(r.RemoteAddr)
	if peerIP == nil {
		return "ip:unknown"
	}
	if !ipInNetworks(peerIP, trustedProxies) {
		return "ip:" + peerIP.String()
	}

	forwardedValues := r.Header.Values("X-Forwarded-For")
	if len(forwardedValues) == 0 {
		return "ip:" + peerIP.String()
	}
	forwarded := strings.Split(strings.Join(forwardedValues, ","), ",")
	if len(forwarded) > 32 {
		return "ip:" + peerIP.String()
	}
	chain := make([]net.IP, 0, len(forwarded))
	for _, value := range forwarded {
		ip := net.ParseIP(strings.TrimSpace(value))
		if ip == nil {
			return "ip:" + peerIP.String()
		}
		chain = append(chain, ip)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if !ipInNetworks(chain[i], trustedProxies) {
			return "ip:" + chain[i].String()
		}
	}
	return "ip:" + chain[0].String()
}

func requestIP(remoteAddr string) net.IP {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		remoteAddr = host
	}
	return net.ParseIP(strings.Trim(remoteAddr, "[]"))
}

func ipInNetworks(ip net.IP, networks []*net.IPNet) bool {
	for _, network := range networks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func parseTrustedProxyCIDRs(value string) ([]*net.IPNet, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var networks []*net.IPNet
	for _, entry := range strings.Split(value, ",") {
		cidr := strings.TrimSpace(entry)
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, fmt.Errorf("invalid GATEWAY_TRUSTED_PROXY_CIDRS entry %q: %w", cidr, err)
		}
		networks = append(networks, network)
	}
	return networks, nil
}

func envOr(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func positiveEnvInt(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return parsed, nil
}

func mutationOrigin(appPublicURL string) (string, error) {
	appPublicURL = strings.TrimSpace(appPublicURL)
	if appPublicURL == "" {
		return "", nil
	}
	parsed, err := url.Parse(appPublicURL)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("APP_PUBLIC_URL must use http or https")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("APP_PUBLIC_URL must include a host")
	}
	return strings.ToLower(parsed.Scheme + "://" + parsed.Host), nil
}

func validCookieMutationOrigin(r *http.Request, allowedOrigin string) bool {
	if allowedOrigin == "" || r.Header.Get("Cookie") == "" {
		return true
	}
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return true
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	origin = strings.ToLower(parsed.Scheme + "://" + parsed.Host)
	return origin == allowedOrigin
}

func buildGatewayRoutes(specs []gatewayRouteSpec, transport http.RoundTripper, signer *principal.Signer) []gatewayRoute {
	routes := make([]gatewayRoute, 0, len(specs))
	for _, spec := range specs {
		target, err := url.Parse(spec.target)
		if err != nil {
			continue
		}
		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.Transport = transport
		originalDirector := proxy.Director
		proxy.Director = func(request *http.Request) {
			originalDirector(request)
			signPrincipal(request, signer, time.Now())
		}
		proxy.ModifyResponse = func(response *http.Response) error {
			response.Header.Del("X-Correlation-ID")
			response.Header.Del("Traceparent")
			response.Header.Del("Tracestate")
			return nil
		}
		proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
			httpx.Error(w, http.StatusServiceUnavailable, "upstream service unavailable")
		}
		routes = append(routes, gatewayRoute{prefix: spec.prefix, proxy: proxy})
	}
	return routes
}

// signPrincipal replaces the gateway-resolved identity headers with one signed
// token. Downstream services trust identity only from that token, and the
// shared gateway secret is never forwarded to them.
func signPrincipal(request *http.Request, signer *principal.Signer, now time.Time) {
	customerID := request.Header.Get("X-Customer-ID")
	role := request.Header.Get("X-Principal-Role")
	email := request.Header.Get("X-Customer-Email")
	request.Header.Del("X-Gateway-Auth")
	request.Header.Del(principal.Header)
	request.Header.Del("X-Customer-ID")
	request.Header.Del("X-Principal-Role")
	request.Header.Del("X-Customer-Email")
	if customerID == "" || signer == nil {
		return
	}
	token, err := signer.Sign(principal.Claims{Subject: customerID, Role: role, Email: email}, now)
	if err != nil {
		log.Printf("could not sign principal: %v", err)
		return
	}
	request.Header.Set(principal.Header, token)
}

type introspectedPrincipal struct {
	CustomerID    string `json:"customerId"`
	PrincipalRole string `json:"principalRole"`
	Email         string `json:"email"`
}

// emailRoutes are the only routes that receive the customer's verified email:
// each sends that customer emails they asked for (stock alerts, price drops on
// saved products, the reminder for a saved cart). Admin routes receive the
// staff member's email for the activity log.
var emailRoutes = []string{"/v1/stock-alerts", "/v1/wishlists", "/v1/carts/saved", "/v1/admin"}

func setVerifiedCustomerEmail(r *http.Request, email string) {
	r.Header.Del("X-Customer-Email")
	if email == "" {
		return
	}
	for _, route := range emailRoutes {
		if routeMatches(route, r.URL.Path) {
			r.Header.Set("X-Customer-Email", email)
			return
		}
	}
}

func authenticatedPrincipal(incoming *http.Request, client *http.Client, identityURL, secret string) introspectedPrincipal {
	request, err := http.NewRequestWithContext(incoming.Context(), http.MethodGet, identityURL+"/v1/auth/introspect", nil)
	if err != nil {
		return introspectedPrincipal{}
	}
	request.Header.Set("X-Gateway-Auth", secret)
	request.Header.Set("Cookie", incoming.Header.Get("Cookie"))
	response, err := client.Do(request)
	if err != nil || response.StatusCode != http.StatusOK {
		if response != nil {
			response.Body.Close()
		}
		return introspectedPrincipal{}
	}
	defer response.Body.Close()
	var body introspectedPrincipal
	if json.NewDecoder(response.Body).Decode(&body) != nil {
		return introspectedPrincipal{}
	}
	return body
}

// loginAccountKey returns a stable, non-reversible key for the email in a
// login body, or "" when the body has no usable email.
func loginAccountKey(body []byte) string {
	var request struct {
		Email string `json:"email"`
	}
	if json.Unmarshal(body, &request) != nil {
		return ""
	}
	email := strings.ToLower(strings.TrimSpace(request.Email))
	if email == "" || len(email) > 320 {
		return ""
	}
	sum := sha256.Sum256([]byte("shopclass:login:" + email))
	return hex.EncodeToString(sum[:16])
}

// routeTable maps path prefixes to upstream services; the first match wins.
func routeTable() []gatewayRouteSpec {
	return []gatewayRouteSpec{
		{"/v1/products", "http://catalog:8081"},
		{"/v1/homepage", "http://catalog:8081"},
		{"/v1/orders", "http://orders:8083"},
		{"/v1/order-tracking", "http://orders:8083"},
		{"/v1/stock", "http://inventory:8082"},
		{"/v1/stock-alerts", "http://inventory:8082"},
		{"/v1/provider-webhooks", "http://payments:8084"},
		{"/v1/payments", "http://payments:8084"},
		{"/v1/checkouts", "http://checkout:8085"},
		{"/v1/order-workflows", "http://order-processing:8086"},
		{"/v1/analytics", "http://analytics:8087"},
		{"/v1/carts", "http://cart:8088"},
		{"/v1/wishlists", "http://cart:8088"},
		{"/v1/quotes", "http://pricing:8089"},
		{"/v1/auth", "http://identity:8090"},
		{"/v1/seller/products", "http://catalog:8081"},
		{"/v1/seller/media", "http://catalog:8081"},
		{"/v1/media", "http://catalog:8081"},
		{"/v1/seller/shipments", "http://fulfilment:8094"},
		{"/v1/seller/earnings", "http://settlements:8098"},
		{"/v1/seller/analytics", "http://analytics:8087"},
		{"/v1/admin/shipments", "http://fulfilment:8094"},
		{"/v1/admin/coupons", "http://pricing:8089"},
		{"/v1/coupons", "http://pricing:8089"},
		{"/v1/admin/users", "http://identity:8090"},
		{"/v1/seller", "http://sellers:8093"},
		{"/v1/admin/sellers", "http://sellers:8093"},
		{"/v1/admin/products", "http://catalog:8081"},
		{"/v1/admin/homepage", "http://catalog:8081"},
		{"/v1/admin/payments", "http://payments:8084"},
		{"/v1/admin/fraud", "http://fraud:8099"},
		{"/v1/admin/orders", "http://orders:8083"},
		{"/v1/admin/payouts", "http://settlements:8098"},
		{"/v1/admin/audit", "http://analytics:8087"},
		{"/v1/admin/returns", "http://fulfilment:8094"},
		{"/v1/returns", "http://fulfilment:8094"},
		{"/v1/return-links", "http://fulfilment:8094"},
		{"/v1/invoices", "http://invoicing:8092"},
		{"/v1/invoice-documents", "http://invoicing:8092"},
		{"/v1/fulfilments", "http://fulfilment:8094"},
		{"/v1/search", "http://search:8095"},
		{"/v1/reviews", "http://reviews:8096"},
		{"/v1/admin/reviews", "http://reviews:8096"},
		{"/v1/commissions", "http://commissions:8097"},
		{"/v1/settlements", "http://settlements:8098"},
	}
}

// routeMatches reports whether path falls under prefix.
func routeMatches(prefix, path string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// targetFor returns the upstream that serves path, or "" when none does.
func targetFor(specs []gatewayRouteSpec, path string) string {
	for _, spec := range specs {
		if routeMatches(spec.prefix, path) {
			return spec.target
		}
	}
	return ""
}
