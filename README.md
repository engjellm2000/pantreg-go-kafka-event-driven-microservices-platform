# ShopClass Commerce Platform

An Albanian-first, event-driven e-commerce platform. Each service owns its
database and publishes integration events through a transactional outbox.

## Current vertical slice

- `catalog`: product write/read API; its database schema includes a product
  outbox for `ProductPublished`.
- `inventory`: stock reservation API; its database schema includes reservation
  events, an inbox for deduplication, and confirms active holds after payment
  capture so paid stock cannot expire back into availability.
- `orders`: idempotent order-submission API; its schema includes its outbox and
  an inbox for inventory and payment results. It emits `OrderPaid` only after
  payment capture and order-wide inventory confirmation are both committed.
- `payments`: provider webhook reconciliation API; captures payment results,
  treats identical provider retries idempotently, rejects conflicting capture
  references, updates the local payment record, and publishes `PaymentCaptured`
  for Orders and Inventory to reconcile.
- `checkout`: idempotent checkout boundary with a service-owned database and
  transactional `CheckoutStarted` outbox event.
- `order-processing`: monotonic saga projection driven by Orders outcomes and
  inventory reservation events.
- `fraud`: event-fed, explainable order-risk assessment with an administrator
  review queue. Orders does not request payment until both fraud approval and
  inventory reservation are complete.
- `analytics`: event-consumer projection for operational and commerce metrics.
- `cart`: customer-owned cart aggregate with mutable product-line state.
- `pricing`: authoritative price lists and immutable, expiring quote snapshots.
- `gateway`: a public edge reverse proxy with correlation IDs and basic rate
  limiting. Rate-limit client IPs come from the network peer by default. When
  deployed behind a trusted reverse proxy, configure
  `GATEWAY_TRUSTED_PROXY_CIDRS` with only that proxy's CIDRs to enable safe
  `X-Forwarded-For` parsing; never trust this header from arbitrary peers.
- `identity`: customer registration and password or Google, Apple, and Facebook
  sign-in with Argon2id password hashes, provider-backed identities, and
  server-side sessions. The gateway resolves an HttpOnly session into a trusted
  customer header for downstream services.
- `notifications`: durable, idempotent consumer for transactional-email
  requests. It persists delivery work, retries transient SMTP failures, and
  remains dormant until SMTP credentials are configured.
- `invoicing`: customer-scoped invoice projection built idempotently from
  placed-order events. An Orders-authorized `OrderPaid` event issues the invoice, stores
  an immutable PDF, publishes `InvoiceIssued`, and queues a signed-in customer
  email notification. It is not a fiscal/tax invoice until fiscalization policy
  and adapter approval are implemented.
- `fulfilment`: creates delivery work from placed orders, snapshots the Kosovo
  address, generates a tracking reference, and consumes `OrderPaid` and order
  failure/cancellation events to advance or stop shipment state.
- `sellers` + `catalog`: seller applications are approved by administrators;
  approved sellers create and edit their own listings. Catalog resolves seller
  identity server-side and only publishes `PUBLISHED` listings after moderation.
- `web`: Albanian Next.js storefront shell.

The services are intentionally independently runnable. The local Compose stack
supplies Kafka, PostgreSQL (one database per service), Redis, and the services.
Service APIs use their own PostgreSQL repositories, transactional outboxes and
idempotent event consumers. The local stack is a development deployment, not a
claim of production durability.

Checkout is a saga across the service-owned databases, not a distributed ACID
transaction. Inventory reserves and expires every line for an order atomically.
Orders is the authority for payment acceptance: it emits `PaymentRequested`
only after fraud allows the order and inventory is reserved, then emits
`OrderPaid` only when the capture and inventory confirmation have both arrived.
Cash on delivery: Payments records the payment as `AUTHORIZED` and emits
`PaymentAuthorized`; Inventory confirms the hold and Orders moves to `CONFIRMED`
(`OrderConfirmed`), which releases the shipment. When fulfilment marks the
shipment `DELIVERED`, Payments captures the cash payment and Orders emits
`OrderPaid` (invoice, seller accrual). Installment methods are rejected unless
`CHECKOUT_INSTALLMENTS_ENABLED=true` because no bank-approval workflow exists.
Seller commissions accrue only on `OrderPaid`, are voided for orders that end
unpaid, are reversed proportionally on refunds, and stay pending in Settlements
for `SETTLEMENT_HOLD_DAYS` (default 14) before they can be paid out.
Orders fail closed if fraud assessment is unavailable; any held inventory still
expires through the existing reservation lifecycle. If a capture arrives
after an order becomes non-payable, the order enters `REFUND_REQUESTED` and
Payments exposes the captured amount for administrator reconciliation; no real
bank refund is issued automatically. The outbox relay preserves pending event
order per topic and aggregate key, while inbox records make consumer effects
idempotent.

Fraud rules v1 use only order velocity and item count: a fifth order by the
same customer within one hour or a basket of ten or more items is held for
review. Rules never automatically reject an order. Administrators review cases through
`GET /v1/admin/fraud/cases` and resolve them with
`POST /v1/admin/fraud/cases/{orderID}/decision` (`ALLOW` or `DENY`, with a
required note). Both routes require an authenticated `ADMIN` or `SUPER_ADMIN`
session. This is an explainable baseline, not a calibrated fraud model; tune it
against measured false-positive and fraud outcomes before production use.

## Marketplace storefront

The storefront at `web/` is Albanian-first and labels whether each item is sold
by ShopClass or a partner. Its merchant contract is
documented in `contracts/catalog-api.md`. Seller listing identity is resolved
server-side; checkout snapshots that identity onto each order line.
The storefront falls back to clearly labelled sample products until the
catalogue is populated. Its cart persists in the browser. Checkout requires a
signed-in customer; its server route creates an authoritative pricing quote
and starts an idempotent checkout. The checkout event creates an order
asynchronously through the existing saga, so the confirmation reference is the
checkout ID rather than the eventual order ID. Contact and delivery details are
snapshotted. Raiffeisen card checkout uses the bank's hosted RaiAccept flow and
is shown only when merchant credentials and HTTPS return/notification URLs are
configured. Local Compose keeps COD available and leaves card payments disabled
by default; the signed development webhook remains available for smoke tests.

Catalog publishes price and currency only after listing approval. The pricing
and search services consume publication and removal events idempotently, so
unapproved or suspended listings are not available for search or checkout.
Search keeps category and seller data in its event-fed PostgreSQL projection.
`GET /v1/search/suggestions?q=...` powers the debounced product typeahead;
`GET /v1/search` provides bounded, relevance-ranked results with category,
seller, currency, price-range, sorting, and pagination filters. Price ranges
and price sorting require an explicit currency.

The identity service is available through the gateway at `/v1/auth`. Compose
defaults to not exposing verification tokens and to non-secure cookies for
local HTTP development. Before deploying over HTTPS, set
`IDENTITY_DEV_EXPOSE_TOKENS=false`, `COOKIE_SECURE=true`, and configure a real
transactional email provider. For local testing without email delivery, you
may explicitly set `IDENTITY_DEV_EXPOSE_TOKENS=true` in `.env`; never use that
setting in a deployed environment. Set `APP_PUBLIC_URL` to the public
storefront URL; the identity service rejects HTTPS configuration if secure
cookies are disabled or development tokens are exposed.

Google, Apple, and Facebook sign-in are enabled independently by setting the
provider credentials in `.env`. Register each callback as an exact redirect URI:
`http://localhost:3000/api/auth/oauth/google/callback`,
`http://localhost:3000/api/auth/oauth/apple/callback`, or
`http://localhost:3000/api/auth/oauth/facebook/callback` for local development;
replace the origin with `APP_PUBLIC_URL` in deployed environments. Google uses
`GOOGLE_OAUTH_CLIENT_ID` and `GOOGLE_OAUTH_CLIENT_SECRET`. Apple uses
`APPLE_SERVICE_ID`, `APPLE_TEAM_ID`, `APPLE_KEY_ID`, and
`APPLE_PRIVATE_KEY_BASE64` (base64-encoded contents of the Apple `.p8` key).
Facebook uses `FACEBOOK_APP_ID` and `FACEBOOK_APP_SECRET`. Leave a provider's
variables empty to keep its button unavailable; partial provider configuration
prevents the identity service from starting. Keep client secrets and private
keys only in the environment or a secret manager, never in source control.

To activate email delivery, set `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`,
`SMTP_PASSWORD`, and `EMAIL_FROM`. STARTTLS is required by default
(`SMTP_REQUIRE_TLS=true`) and each SMTP connection has a bounded timeout.
The notification service persists each attempt, uses an explicit delivery
lease, and moves a message to `DEAD` after five failed attempts for operator
review.

### Product photos

Sellers upload up to 12 photos per product in the seller panel (JPEG, PNG or WebP, up to 10 MB, at least 300×300), reorder them (the first is the main photo) and remove them; a public HTTPS address can still be pasted instead.

1. The storefront (`web/app/api/seller/media`) checks that the file really is an image (decompression bombs refused), turns it upright from the camera's orientation tag, removes its metadata (a phone photo's GPS position among it), shrinks it to fit 2000×2000 and saves it as WebP.
2. The catalog service stores it in S3-compatible storage under `products/<seller>/<random>.webp`, records which shop owns it, and accepts only real WebP of at most 3 MB (a seller can call the API directly). A listing may use only its own shop's uploads.
3. Photos are served at `/media/products/...` with a one-year cache and resized for each card and photo by the Next.js image optimizer, like images from other hosts.

Storage is any S3-compatible service, set with `S3_ENDPOINT`, `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY` and `S3_SECRET_KEY`: Compose runs SeaweedFS (`media-storage`, a pinned `chrislusf/seaweedfs` image; MinIO no longer publishes free images); production uses Amazon S3 or Cloudflare R2 (`S3_REGION auto`). In Kubernetes the endpoint and keys are optional entries of the `shopclass-app` secret; without them the catalog runs with uploads switched off. The bucket is created on first start.

The product page shows every photo with thumbnails, arrows, a counter, keyboard arrows, swiping on phones and a full-screen view (Escape closes it).

Sellers can describe each photo in a sentence (up to 150 characters, stored in `image_alts` in photo order). The description becomes the photo's alt text on the product page, read by screen readers and used by image search; without one it is "<product name>, foto N". Product cards keep an empty alt, because the name is printed right beside the photo.

Once a day the catalog deletes photos that no listing and no homepage content uses: ones a seller removed from a listing, or uploaded for a listing that was never saved. A photo is kept for 24 hours after upload, so a listing still being written keeps its photos. The file is deleted before its record, so a failed delete is retried the next day. With several catalog replicas, one runs the cleanup (a Postgres advisory lock).

### Buyers' review photos

Buyers can add up to 4 photos to a review (account → order → "Vlerëso produktet"). Each is processed like a seller's photo (checked, turned upright, metadata including GPS removed, WebP) and stored by the reviews service, in the same storage under `reviews/<random>.webp`. Only customers who received the product may upload (20 photos a day at most). Photos become public only with their review, after an administrator approves it in `/admin` → "Vlerësime për shqyrtim", which shows them large enough to judge. On the product page they appear under the product photos as "Fotot nga blerësit" and on each review, opening a full-screen viewer with the review's stars and text. Uploads never attached to a review are deleted after a day.

### Search

Search forgives what shoppers type:

- **Case and accents:** "kepuce" finds "Këpucë". The index keeps a folded copy of the text (`search_folded`).
- **Word beginnings:** "galax" finds Galaxy.
- **Synonyms:** "handy" finds phones (`searchSynonyms` in `services/search/cmd/search/search_text.go`).
- **Typos:** a misspelt word is replaced by the closest word of the catalogue, within one edit for 4–5 letters and two for longer words. Swapped neighbouring letters count as one edit, so "iphnoe" finds iPhone. The page then says which word it searched for.
- **No exact match:** results that match any word or are merely similar are shown, marked as the closest matches, instead of an empty page.

### Seller statistics

The seller panel shows, per listing and per day over the last 7 or 30 days:

- views,
- add-to-cart clicks,
- paid orders and units,
- gross sales (VAT included, after discounts),
- conversion.

The storefront reports a product view or an add-to-cart at most once per browser session and product, with no identifier of the shopper (`POST /v1/analytics/interactions`, rate limited at the gateway). The analytics service learns which shop sells each product from `ProductPublished` and order lines. It resolves the signed-in seller with the sellers service, so a seller sees only their own listings. Numbers are kept 30 days. Sales are counted from paid orders, so cash-on-delivery orders appear once delivered and paid.

### Often bought together

The product page ("Blihen shpesh bashkë") and the cart ("Blerësit shtuan edhe këto") show products that were in the same paid orders. When an order is paid, the analytics service counts every pair of different products in it, in both directions (`analytics_co_purchases`). `GET /v1/analytics/bought-together?productIds=…` returns the most frequent partners and never the products asked about. A pair is shown only once at least two different orders contained it, so a recommendation never reveals one shopper's basket. Pairs not bought together for a year are dropped. Orders paid before this feature are not counted, so the sections stay hidden until enough new orders arrive.

## Run locally

1. Copy `.env.example` to `.env` and replace development-only secrets.
2. Run `docker compose up --build`. A fresh stack fills itself with a demo
   catalogue (`CATALOG_SEED_DEMO_DATA`) and gives each demo product 50 units of
   stock (`INVENTORY_SEED_DEMO_STOCK`; counts set later are kept), so it can be
   browsed and bought straight away. Turn both off outside development.
3. Open `http://localhost:3000` for the storefront and `http://localhost:8080`
   for the gateway.
4. Open `http://localhost:9090` for the local Prometheus UI. The gateway's
   `/metrics` endpoint requires the `METRICS_TOKEN` bearer secret; replace the
   development value before exposing this stack outside a trusted machine.

The Compose-published storefront, gateway, and Prometheus ports bind to
loopback, so they are not exposed to other machines on the local network. Put a
TLS-terminating reverse proxy in front of the stack for a public deployment.

Use `docker compose ps` to inspect service health; the storefront probe checks
its lightweight `/api/health` route.
Set `APP_PUBLIC_URL` to the storefront's public HTTPS origin before production
deployment. It is used by canonical metadata, robots, and the sitemap.
The gateway applies Redis-backed fixed-window limits to login, registration,
email verification, OAuth starts and callbacks, checkout writes, and product
search/typeahead. Configure
`GATEWAY_AUTH_LIMIT`, `GATEWAY_CHECKOUT_LIMIT`, `GATEWAY_SEARCH_LIMIT`, and
`GATEWAY_REDIS_URL`. If Redis is unavailable, limited requests fail closed with
HTTP 503 rather than bypassing their limits.
Prometheus evaluates reliability alerts for unavailable services, elevated HTTP
5xx rates, Kafka metrics, stalled outboxes, and dead-letter publishes. View
active alerts at `http://localhost:9090/alerts`; external alert notifications
are not configured.

Run backend checks with `go vet ./...` and `go test ./...`. From `web/`, run the
storefront checks with `npm test`, `npm run lint`, and `npm run build`. API and
event schemas live in `contracts/`; changing a public contract requires a
compatibility review.
Run the seller-to-invoice Compose smoke test with
`pwsh -File tests/compose-smoke.ps1` (Windows PowerShell 5.1 also works). It
needs `IDENTITY_DEV_EXPOSE_TOKENS=true` and `GATEWAY_AUTH_LIMIT` of at least 15
on identity and the gateway for the duration of the run.
Check storefront styling changes with the visual diff: freeze the current look
with `powershell -File tests/visual-diff.ps1 -SetBaseline`, change and rebuild
`web`, then run `powershell -File tests/visual-diff.ps1`. It screenshots 11
pages at desktop and mobile widths on both builds and writes differences to
`tmp/visual-diff` (exit code 1 when a page differs).

## Reliability rules

1. Write model changes and outbox records commit in one database transaction.
2. Kafka delivery is at least once; every consumer must be idempotent.
3. Kafka keys are aggregate IDs, retaining per-aggregate ordering.
4. No service reads or writes another service's database.
5. Payment details stay with the PCI-compliant provider.
6. Consumers retry failures a bounded number of times, then publish the original
   message and failure metadata to `<source-topic>.dlq`. Operators can replay a
   bounded batch with `DLQ_TOPIC=<topic>.dlq`,
   `KAFKA_BOOTSTRAP_SERVERS=<brokers>`, and
   `go run ./platform/eventbus/cmd/replay`.
7. HTTP services use shared request, header, and keep-alive timeouts and cap
   request headers at 1 MiB.
8. HTTP services handle interrupt and termination signals by draining active
   requests and cancelling background workers before closing their database pool.
9. Kafka consumers reconnect with bounded exponential backoff after broker or
   consumer errors; uncommitted deliveries remain eligible for redelivery.
10. Outbox relays poll every 500 ms when healthy and use bounded exponential
    backoff when a database or broker operation fails.
11. Compose long-running services use `unless-stopped` restart policies and a
    30-second graceful-stop window. The Kafka initializer remains a one-shot
    task and does not restart.

   The local monitoring slice scrapes low-cardinality request counts and latency
   histograms from the gateway and each HTTP service every 15 seconds, retaining
   seven days of samples. Metrics endpoints require the shared `METRICS_TOKEN`
   bearer secret and remain internal to the Compose network except at the gateway.
   Database pool and transactional outbox backlog/age metrics are exposed by
   services that own outboxes. HTTP services expose a process-local counter for
   successful DLQ publishes. Kafka exporter metrics are scraped for broker/topic
   and consumer-group lag. Trace-span instrumentation and export remain follow-up
   work.

HTTP services also emit structured access records with the service name, method,
matched route template, status, duration, correlation ID, and trace ID. Records
omit raw paths, query strings, headers, and request bodies; health-check routes
are excluded. Set `SHOPCLASS_SERVICE` to override the service name inferred from
the executable.

Health probes distinguish process liveness (`/livez`) from dependency readiness
(`/readyz`); liveness stays successful during a database outage so orchestrators
do not restart healthy processes while readiness removes them from service.

Database pools use bounded connect, ping, and idle-connection health-check
timeouts. Configure `DB_CONNECT_TIMEOUT_SECONDS`,
`DB_PING_TIMEOUT_SECONDS`, and `DB_HEALTH_CHECK_SECONDS` from
`.env.example` for the local or deployed database network profile.
Readiness probes use the pool's configured ping timeout (or the configured
`DB_PING_TIMEOUT_SECONDS` default for pools using library defaults), so a
saturated or unreachable database cannot leave probe requests waiting
indefinitely.
Database statements also use a 30-second server-side statement timeout,
configurable with `DB_STATEMENT_TIMEOUT_SECONDS`.
HTTP requests accept W3C `traceparent` headers, generate a valid one when absent
or malformed, and propagate the edge-owned value through gateway routes. The
gateway removes downstream trace response echoes so callers receive a single
authoritative `traceparent` and `X-Correlation-ID` pair.

## Service identity

The gateway resolves the session (or guest checkout identity) and forwards it
to services as a short-lived Ed25519-signed `X-Principal` token. Services wrap
their handlers with `principal.Protect`, which discards any inbound
`X-Customer-ID`, `X-Principal-Role` or `X-Customer-Email` header and re-creates
them only from a verified token, so no network peer can impersonate a customer
or administrator. Only the gateway holds `PRINCIPAL_SIGNING_KEY`; every service
gets `PRINCIPAL_VERIFY_KEY`. Generate a pair with
`go run ./platform/principal/cmd/keygen`; the pair in `.env.example` is a
published development key that the gateway refuses when `APP_PUBLIC_URL` is
HTTPS.

The storefront forwards the client address (the entry recorded by the
`TRUSTED_PROXY_HOPS` reverse proxies in front of it) so gateway rate limits are
per client, not per storefront server. Logins are also limited per account.

Production deployment, secrets, network policy and backup/restore are described
in `docs/PRODUCTION_INFRASTRUCTURE.md`; Kubernetes manifests are generated by
`infrastructure/kubernetes/generate.py`.

## Documentation

| Document | What it covers |
| --- | --- |
| [System guide (plain text)](docs/PANTREG_SYSTEM_GUIDE.txt) | Everything in one place: services, events, order flow, sign-in, storefront, running, testing, CI, production |
| [Architecture overview](docs/ECOMMERCE_ARCHITECTURE_OVERVIEW.md) | Services, data ownership, events and the order saga |
| [Architecture decisions](docs/ARCHITECTURE.md) | Phase 1 decision record |
| [Learning guide](docs/SOFTWARE_ARCHITECTURE_LEARNING_GUIDE.md) | The architecture explained step by step |
| [Product](docs/PRODUCT.md) and [design system](docs/DESIGN.md) | Who the storefront serves and how it looks |
| [Storefront redesign](docs/ui-redesign/README.md) | Before/after screenshots and the design tokens |
| [Deploying to Google Cloud](docs/DEPLOY_GCP.md) | GKE, Cloud SQL, Argo CD: one-time setup, staging and production releases, rollback |
| [Production infrastructure](docs/PRODUCTION_INFRASTRUCTURE.md) | Deployment, secrets, network policy, backups |
| [Production rollout](docs/PRODUCTION-ROLLOUT.md) | Rolling out to production |
| [Readiness report](docs/PRODUCTION_READINESS_REPORT.md) | Production readiness review |
| [Test report](docs/testing/TEST_REPORT_2026-12-01.md) | What was tested, found and fixed, and how to rerun it |
