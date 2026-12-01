# ShopClass — Production Readiness Report

**Audit date:** 2026-11-30
**Scope:** Entire repository — 19 Go services, `platform/` library, `contracts/`, Next.js storefront (`web/`), Compose, Kubernetes/Helm, monitoring, CI, tests.
**Method:** Read every service and migration; ran the Go and storefront test suites; probed the already-running local Compose stack with **read-only** requests and `SELECT` queries. No application code was modified and no data was written (one storefront search request and one load test of `GET /v1/products` were issued against the local stack).

---

## 0. Remediation status (P0)

| P0 | Status | Change |
|---|---|---|
| SEC-02 client-priced `POST /v1/orders` | **Fixed** | Handler and request type removed (`services/orders`). Orders are created only from a consumed pricing quote via checkout. |
| SEC-03 anonymous `POST /v1/reservations` | **Fixed** | Handler and gateway route removed. Orders now skips inventory events for unknown orders instead of retrying them into the DLQ. |
| SEC-01 forgeable identity headers | **Fixed** | New `platform/principal`: gateway signs a 60-second Ed25519 `X-Principal` token; every service is wrapped in `principal.Protect`, which strips `X-Customer-ID` / `X-Principal-Role` / `X-Customer-Email` and rebuilds them only from a verified token. The gateway no longer forwards `AUTH_GATEWAY_SECRET` to services; remaining internal secret checks are constant-time. The gateway refuses the published development key when `APP_PUBLIC_URL` is HTTPS. |
| SEC-04 site-wide rate limits | **Fixed** | Storefront forwards the client address recorded by its trusted proxy (`TRUSTED_PROXY_HOPS`); gateway trusts `X-Forwarded-For` only from the storefront CIDR; logins additionally limited per account (hashed email). |
| BIZ-03 sellers cannot manage listings | **Fixed** | Storefront proxy accepts catalog's 32-hex IDs; new seller stock endpoint (`GET/PUT /v1/seller/products/{id}/stock`, ownership checked in catalog, stored via inventory's internal API) and a stock control in the seller UI. Seller order/earnings views remain P1 (BIZ-14). |
| BIZ-01 COD never completes | **Fixed** | `PaymentAuthorized` → inventory confirms the hold → order `CONFIRMED` (`OrderConfirmed`) → shipment `READY`; on `DELIVERED` Payments captures the cash and Orders emits `OrderPaid`. Installment methods are hidden and rejected unless `CHECKOUT_INSTALLMENTS_ENABLED=true` (BIZ-05). |
| BIZ-02 earnings credited before payment | **Fixed** | Commissions recorded at placement as `AWAITING_PAYMENT`, accrued only on `OrderPaid`, voided on cancel/fail/compensation, reversed proportionally on refunds (`CommissionReversed`). Settlements books accruals as **pending** for `SETTLEMENT_HOLD_DAYS` (default 14) before release to available; reversals draw from pending first, then available. |
| INF-01…04 durable infrastructure | **Addressed in repo; provisioning is an operator task** | Compose: named volumes for all 19 databases and Kafka, configurable topic partitions/replication. Kubernetes: generated Kustomize base + production overlay for all 21 workloads (restricted PSS, non-root, read-only FS, PDBs, HPAs, TLS ingress, default-deny NetworkPolicies, replicated topic job, per-service secret scoping). `docs/PRODUCTION_INFRASTRUCTURE.md` defines managed Postgres/Kafka/Redis requirements, secrets, backup (PITR + logical dumps), RPO/RTO and the restore runbook. Web image now runs as non-root. |

**Verification (2026-11-30, local Compose):** `go vet` and `go test ./...` pass (new tests for principal tokens, gateway signing, login-account keys, commission reversal, settlement split/hold, installment gating, COD capture decision); storefront lint, typecheck and 15 tests pass; Kubernetes overlay renders with `kubectl kustomize`. The full `tests/compose-smoke.ps1` passes, including the new COD lifecycle (confirmed → ready → delivered → paid → invoiced → commission accrued as pending) and assertions that `POST /v1/orders` (405) and `POST /v1/reservations` (404) are gone. Direct in-network probes with forged `X-Principal-Role`/`X-Customer-ID` headers get 401/403 from catalog, settlements, orders and pricing; a storefront search is now rate-limited under the client address, not the storefront container's.

Existing local data created before the fix is not migrated: seller balances already credited at placement remain, and running Compose database/Kafka containers keep their anonymous volumes until recreated (recreating them starts with empty named volumes).

## 0b. Remediation status (P1)

| Finding | Status | Change |
|---|---|---|
| REL-03 migrations / BIZ-16 boot seed | **Fixed** | `platform/migrate`: versioned files applied once under an advisory lock, recorded in `schema_migrations`. Demo catalogue moved to `seed/demo_catalog.sql`, applied only with `CATALOG_SEED_DEMO_DATA=true`. Orders regains a unique `checkout_id`. |
| REL-01 transient errors dead-lettered | **Fixed** | Consumers retry transient failures until they succeed (capped backoff, `eventbus_consumer_retries_total`); malformed JSON, missing rows, SQLSTATE 22/23 and explicit `eventbus.Permanent` errors go to the DLQ. |
| INF-05 Kafka/Redis/DB credentials | **Fixed in code/config** | Kafka TLS + SASL (PLAIN / SCRAM-SHA-256/512) via env; Redis password; optional per-service DB passwords. Managed-service TLS is an operator task. |
| SEC-05 OAuth pre-hijacking | **Fixed** | Linking an unverified account resets its password and revokes sessions; Facebook cannot auto-link existing accounts; MFA accounts must use password + code. |
| SEC-06 dev capture webhook | **Fixed** | Registered only with `PAYMENTS_DEV_WEBHOOK=true` (Compose dev default; absent in Kubernetes). |
| SEC-07 public analytics events | **Fixed** | Admin-only. |
| REL-04 gateway timeouts | **Fixed** | 25 s for payment, provider-webhook and auth routes; 5 s elsewhere; storefront timeouts raised to match. |
| BIZ-06 payment amount / double charge | **Fixed** | `PaymentCaptured` carries amount/currency; Orders sends mismatches to compensation; verified duplicate captures are recorded and alerted for refund. |
| BIZ-07 duplicate quote lines | **Fixed** | Rejected with 400. |
| BIZ-08 inventory oversell | **Fixed** | `on_hand` / `reserved` / derived `available`; release only lowers `reserved`; dispatch commits stock; stock cannot be set below reserved units; DB errors are no longer "out of stock". |
| BIZ-04 fraud review vs hold | **Fixed** | REVIEW extends holds (`INVENTORY_REVIEW_HOLD_HOURS`, default 24); ALLOW restores the 15-minute payment window; late events are assessed instead of skipped; backlog alert. |
| BIZ-14 marketplace fulfilment | **Fixed** | One shipment per seller; seller shipment queue with dispatch/tracking/delivery; `OrderDelivered` when every shipment is delivered (COD capture trigger); seller earnings view; `WAREHOUSE_AGENT` operator role. |
| BIZ-09 returns and refunds | **Fixed** | Return → approve → receive (optional restock) → refund queued; card refunds via RaiAccept, others via audited manual-refund endpoint; partial refunds no longer revert order status; admin UI. |
| BIZ-10 VAT, shipping, discounts | **Fixed** | VAT-inclusive prices with per-line VAT by tax category (18/8/0 %); per-seller shipping (`PRICING_SHIPPING_FEE_MINOR`, `PRICING_FREE_SHIPPING_THRESHOLD_MINOR`); platform-funded coupons with limits; authoritative checkout preview. |
| BIZ-11 invoicing | **Fixed except fiscalization** | Invoice per seller of record; gap-free numbering per issuer/series/year; VAT lines and summary; buyer/issuer details; credit notes on refunds. Fiscalization is an adapter boundary marked `NOT_FISCALIZED` until a certified provider is connected. |
| BIZ-12 notifications | **Fixed** | Customer order/confirmed/paid/shipped/delivered/cancelled/failed/refunded emails, seller ready-to-ship emails, fraud-review alerts; RFC 2047 subjects and quoted-printable bodies. |
| BIZ-13 account management | **Fixed** | Password reset, resend verification, data export, account deletion (anonymisation), audited role management, TOTP MFA for admins (`IDENTITY_REQUIRE_ADMIN_MFA`), timing-equalised login, credential pruning. |
| INF-06 CI | **Fixed** | `-race`, govulncheck, npm audit, real-Postgres integration job, image build + Trivy + GHCR publish, Compose E2E on Linux, manifest and alert-rule checks. |
| INF-07 observability | **Fixed (2026-12-01)** | Business gauges (order states, stuck orders, failure ratio, review backlog, refunds owed, double charges), new alerts, Alertmanager (`ALERT_WEBHOOK_URL`). **Distributed tracing:** OpenTelemetry via `platform/tracing`, started in `httpx.NewServer` for every service: server spans per request, gateway client spans per upstream call, one consumer span per Kafka message (event type, attempts, dead-lettered). Each flow's trace ID is its correlation ID, so the request that placed an order and every saga step after it form one trace. Export is OTLP/HTTP and opt-in (`OTEL_EXPORTER_OTLP_ENDPOINT`); Compose ships Jaeger at `http://127.0.0.1:16686`. Consumer spans nest under the producing span (events carry `traceparent`). gRPC calls and SQL statements have spans (SQL text only, never arguments). `TRACE_SAMPLE_RATIO` samples whole orders by trace ID: use about 0.1 in production, since tracing every request cost about a third of browse throughput at saturation, while 10% had no measurable cost. |
| Test coverage | **Fixed** | Unit tests for every new rule. `platform/testdb` gives each test a throwaway Postgres database with the service's real migrations (applied twice to prove idempotency); 16 integration tests (`-tags integration`, CI job `integration`) cover the order state machine (fraud allow/deny, COD authorization ordering, single `OrderPaid`), COD capture and card exclusion, return → manual refund with idempotency and over-refund guard, seller earnings hold/release/reversal reconciled to the ledger, quote VAT/shipping/coupon totals and redemption limits, per-issuer sequential invoices and credit notes, per-seller shipments with single `OrderDelivered`, stock oversell protection, and commission accrual/reversal. |

**Verification (2026-11-30, local Compose, rebuilt application containers):** all migrations applied once; all 42 containers healthy; `tests/compose-smoke.ps1` passes end to end (including COD → delivered → paid → invoiced → accrued, removed endpoints, per-seller invoices). One defect was found and fixed during verification: COD capture after dispatch was treated as a reservation conflict. No new dead-letter messages; the 25 pre-existing `commerce.catalog.v1.dlq` messages remain to be replayed (`go run ./platform/eventbus/cmd/replay`).

## 0c. Performance engineering (2026-11-30)

Method: `tests/load` (Go harness through the gateway: browse mix plus shoppers placing COD orders) on the local Compose stack (8 vCPU Docker VM, 42 containers), `pg_stat_statements` on every DB, Prometheus pool/consumer metrics, an opt-in pprof overlay (`docker-compose.profile.yml`) and `tests/load/stages.py`, which rebuilds per-hop saga latency from DB timestamps. Command: `go run ./tests/load -scenario all -duration 60s -concurrency 32 -customers 120`.

| Metric | Baseline | Final | Change |
|---|---|---|---|
| `GET /v1/products` | 77.8 rps, p50 75 ms, p95 275 ms | 447 rps, p50 29 ms, p95 96 ms | 5.7× throughput |
| `GET /v1/products/{id}` | p50 69 ms | 251 rps, p50 25 ms | — |
| `GET /v1/search` | 35.8 rps, p50 412 ms, p99 1.09 s | 198 rps, p50 14 ms, p99 143 ms | 5.5× throughput, 29× faster p50 |
| Search suggestions p50 | 197 ms | 14 ms | 14× |
| Outbox publish delay under load (checkout, avg / max) | 13.9 s / 29 s | 0.29 s p50 / 1.0 s max | ≈40× |
| Idle saga, checkout → CONFIRMED | 1.3 s | 0.46 s | 3× |
| Saga under mixed load, p50 / p99 (360 orders + browse) | 66.9 s / 78.7 s | 11.7 s / 14.5 s | 5.7× |
| Checkout-only burst (360 orders, 3 runs) | — | 114–169 checkouts/s accepted; every saga confirmed; p50 7.3–7.7 s, p99 8.7–9.5 s | — |

Saga "errors" in earlier harness runs were orders observed in `PENDING_FRAUD_REVIEW`. That turned out to be a state-machine bug, fixed below: after the fix, every saga in every run completes with 0 errors.

Changes:

| Area | Change |
|---|---|
| Outbox relay (`platform/eventbus/outbox.go`) | Batches of 500. One `WriteMessages` per topic on long-lived writers, one `UPDATE … WHERE id = ANY($1)`. Drains back-to-back while batches are full, 100 ms idle poll (`OUTBOX_POLL_INTERVAL`). Published rows purged after `OUTBOX_RETENTION_HOURS` (72). **Rejected after measurement:** LISTEN/NOTIFY wake-up. `NOTIFY` takes a database-wide lock at commit, serialising every event-writing transaction (checkout commits queued on `Lock`). |
| Consumers (`platform/eventbus/consumer.go`) | `KAFKA_CONSUMER_WORKERS` (default 3) readers per group, so partitions are processed in parallel with per-key order kept. Async offset commits (1 s window, absorbed by inbox idempotency). New metrics `eventbus_consumer_{handled,handler_seconds,delay_seconds}_total{group}`. **Rejected after measurement:** a 500 ms `MaxWait`. It multiplied idle fetches (Kafka CPU 20% → 85%) with no latency gain, because `MinBytes=1` already returns immediately. |
| Gateway | Session introspection cache keyed by SHA-256 of the session cookie (`GATEWAY_SESSION_CACHE_TTL`, default 5 s, max 1 m). Positive results only; evicted on any `/v1/auth/*` mutation. A session revoked on another device stays usable for at most the TTL on that replica. Upstream keep-alive pool raised (128 idle per host). |
| Search | Stored generated `search_vector tsvector` column with a GIN index, replacing per-row `to_tsvector()` on every query. In-memory response cache (`SEARCH_CACHE_TTL`, 10 s) that coalesces concurrent identical misses, is invalidated locally on catalog events, and never caches errors. |
| Checkout | Retries are answered from a non-locking idempotency lookup, and the quote is read **before** the transaction opens, so no DB connection is held across the first pricing RPC. |
| Identity | Argon2 concurrency bounded to the CPU count, so login bursts queue instead of exhausting memory (19 MiB per hash). |
| Pools | Default `DB_POOL_MAX_CONNS` 10 → 20 (Compose); Kafka topics default to 6 partitions. |
| Orders consumers | Orders joins every saga step, so it runs one reader per partition (`ORDERS_CONSUMER_WORKERS`, default 6) with a 40-connection pool (`ORDERS_DB_POOL_MAX_CONNS`). Its three saga hops dropped from p50 3.5–3.9 s to 2.0–2.8 s during a burst. |
| Orders fraud status (bug fix) | When inventory was reserved before the automatic fraud check finished, the order was set to `PENDING_FRAUD_REVIEW`, the manual-review status. The storefront then told ordinary customers their order was "being verified", and the review backlog counted those orders. Only a REVIEW decision sets that status now; regression test `TestReservationBeforeFraudAssessmentIsNotAReview`. |
| Batched consumer transactions (measured, off by default) | `eventbus.ConsumeBatched` / `eventbus.Begin` apply several events from one partition in one transaction. A failed batch rolls back and replays message by message with the usual retry/DLQ rules (`eventbus_consumer_batch_fallbacks_total`; all-or-nothing integration test). A/B on the orders saga (3 runs each): batch 32 gave p50 7.6–9.4 s and p99 10–18 s; batch 1 gave p50 7.3–7.7 s and p99 8.7–9.5 s. There is no gain because commits cost about 1 ms here, and bigger transactions hold order-row locks that other consumer groups wait on. Kept opt-in (`ORDERS_CONSUMER_BATCH_SIZE`) for deployments where commit latency dominates (remote or synchronously replicated databases). |

**Remaining bottleneck: aggregate CPU of the single test host.** 360 orders submitted within about 3 s all confirm, with p99 under 10 s. The remaining time is queueing in consumers whose goroutines are runnable but not executing, on a Docker VM at load average 20+ on 8 vCPUs (42 containers plus the load generator). Batching did not move it (above). The next meaningful measurement needs more hardware: run the load generator on another machine, and in Kubernetes scale the orders replicas up to the partition count (per-key order holds because each partition has one reader).
---

## 1. Executive summary

### Verdict: **Not production-ready.**

The platform has a thoughtful foundation: per-service databases, transactional outbox, inbox deduplication, idempotency keys on commands, Argon2id passwords, server-side sessions, structured access logs, readiness/liveness split, bounded timeouts and a reasonable storefront security-header set. Much of the reliability *machinery* is present.

However, the audit found **defects that would cause direct financial loss, make the primary payment method unusable, and let any internal-network caller act as an administrator**. Several were confirmed against the running stack, not only by reading code:

| # | Blocking finding (P0) | Evidence |
|---|---|---|
| 1 | Any signed-in customer can place an order at **any price they choose**, attributed to **any seller** (`POST /v1/orders` trusts `totalMinor`, `merchantId`). | Code; endpoint is publicly routed |
| 2 | **Cash-on-delivery orders can never complete.** Nothing captures COD payments; inventory holds expire after 15 min and the order fails. Fulfilment only ships after `OrderPaid`. | Local DB: every COD order not manually captured via the dev webhook is `FAILED` |
| 3 | **Seller payable balances are credited when an order is *placed***, before payment, and are never reversed on cancel/fail/refund. Combined with #1 a seller can mint payable balance. | Code |
| 4 | **Internal services trust `X-Customer-ID` / `X-Principal-Role` from any caller.** Only 3 endpoints check the gateway secret; the secret itself is sent to every service. | Code (grep across services) |
| 5 | **Anonymous inventory reservation** (`POST /v1/reservations`) lets anyone drain stock and poison the Orders event consumer. | Live probe reached the handler without auth |
| 6 | **Gateway rate limits are keyed on the web container's IP**, so the whole site shares 10 logins/min and 120 searches/min. One attacker can lock everyone out. | Live: Redis key `shopclass:ratelimit:search:ip:172.18.0.13` (web container) |
| 7 | **Sellers cannot edit or submit listings from the storefront** (ID-format mismatch in the proxy). | Live: real ID → 404; UUID-shaped ID → reaches backend |
| 8 | **No durable production infrastructure**: no DB/Kafka volumes, single-broker Kafka RF=1, no backups, Kubernetes manifests exist only for the gateway, Helm chart is empty. | Compose / infra files |

Beyond the P0s there are ~30 P1 issues (account pre-hijacking via OAuth, 2-second gateway timeout breaking card payments and OAuth, consumers dead-lettering on transient DB blips, fraud review that always loses the inventory hold, no password reset, no order emails, no tax/VAT, non-sequential invoices, schema migrations that rewrite constraints and catalog rows on every boot, etc.).

**Test coverage is thin where it matters most**: Orders 6.5 %, Inventory 1.1 %, Checkout 3.1 %, Payments 18 %, Settlements 0 %. No test touches a real database or Kafka; the only end-to-end check (`tests/compose-smoke.ps1`) is manual, reads secrets out of running containers and writes directly to databases, and is not in CI.

### Estimated effort to launch-ready
Roughly **8–12 engineer-weeks** for P0 + P1, assuming the existing architecture is kept (it should be — the issues are in implementation and missing flows, not in the service decomposition itself).

---

## 2. Architecture overview

### 2.1 Topology

```
Browser ──HTTPS──► web (Next.js 16, :3000)  ── server-side fetch ──► gateway (:8080) ──► 19 Go services
                     │ /api/* route handlers                         │ session introspection → identity
                     │ cart/favourites in localStorage               │ Redis fixed-window rate limiting
                                                                     │ injects X-Customer-ID / X-Principal-Role / X-Gateway-Auth
Each service:  own PostgreSQL 17 DB  +  transactional outbox → Kafka (16 topics, 1 partition, RF=1)  +  inbox (processed_events)
Internal RPC:  checkout → pricing over gRPC (JSON codec, plaintext); catalog → sellers over HTTP (/internal/seller/resolve)
Observability: Prometheus scrape (bearer token), alerts.yml (no Alertmanager), structured access logs, W3C traceparent (no exporter)
```

### 2.2 Service responsibilities

| Service | Port | Owns | Consumes | Publishes | Notes |
|---|---|---|---|---|---|
| gateway | 8080 | — | — | — | Reverse proxy, auth introspection, guest identity, rate limiting, Origin check |
| identity | 8090 | users, sessions, roles, addresses, OAuth | — | `EmailRequested` | Argon2id, Google/Apple/Facebook |
| catalog | 8081 | products, homepage CMS | `marketplace.sellers.v1` | `ProductPublished/Unpublished` | Listing moderation; seeds data on boot |
| sellers | 8093 | sellers, seller_users | — | `SellerSubmitted/Approved/Suspended` | Profile only; no orders/stock/payout data |
| pricing | 8089 (+gRPC 9089) | prices, quotes | `commerce.catalog.v1` | `PricePublished`, `QuoteCreated` | 15-min quotes |
| search | 8095 | search_products projection | `commerce.catalog.v1` | — | pg_trgm + tsvector |
| inventory | 8082 | stock, reservations, stock alerts | orders, payments | `Reservation*`, `EmailRequested` | 15-min holds |
| cart | 8088 | carts, wishlists | — | `CartUpdated` | **Cart endpoints unused by storefront** (cart lives in localStorage) |
| checkout | 8085 | checkouts, idempotency | — | `CheckoutStarted` | Status never advances past `STARTED` |
| orders | 8083 | orders, lines, idempotency | checkout, inventory, payments, fraud | `OrderPlaced/Paid/Failed/Cancelled`, `PaymentRequested`, compensation | Saga coordinator |
| fraud | 8099 | assessments | orders | `AssessmentCompleted` | Velocity + item-count rules |
| payments | 8084 | payments, refunds, provider notifications | payments (own `PaymentRequested`), orders | `PaymentCaptured/Refunded` | RaiAccept hosted page; dev HMAC webhook |
| order-processing | 8086 | order_workflows | orders, inventory | `OrderProcessing*` | Read projection |
| fulfilment | 8094 | shipments, returns | orders | `Fulfilment*` | One shipment per order |
| invoicing | 8092 | invoices + PDF | orders | `InvoiceIssued`, `EmailRequested` | Not fiscal |
| notifications | 8091 | email_deliveries | `commerce.notifications.v1` | — | SMTP with lease/retry |
| reviews | 8096 | reviews, verified_purchases | orders | `Review*` | Moderated |
| commissions | 8097 | commission_entries | orders (`OrderPlaced`) | `CommissionCalculated` | Flat 10 % |
| settlements | 8098 | ledger, balances, payout batches | commissions | `SettlementCreated` | No payout execution |
| analytics | 8087 | events + aggregates | many | — | Public event dump |

### 2.3 Critical flow: checkout → paid order (as implemented)

1. `web /api/checkout` → `POST /v1/quotes` (pricing computes from its price projection) → `POST /v1/checkouts`.
2. Checkout fetches the quote over gRPC, writes the checkout + `CheckoutStarted` to its outbox, then calls `UseQuote` (remote commit) **before** its own commit.
3. Orders consumes `CheckoutStarted` → creates the order (`PENDING_INVENTORY`, fraud `PENDING`) → `OrderPlaced`.
4. In parallel: Inventory reserves all lines for 15 min (`ReservationMade`); Fraud assesses (`AssessmentCompleted`); Commissions **credits seller payable**; Invoicing creates a draft; Fulfilment creates a shipment `AWAITING_PAYMENT`; Reviews records a "verified purchase".
5. When fraud = ALLOW and inventory reserved → Orders emits `PaymentRequested`; Payments creates a `PENDING` payment.
6. **RAIFFEISEN:** customer opens hosted page; provider notification → Payments verifies with the bank API → `PaymentCaptured` → Inventory confirms holds → Orders emits `OrderPaid` → fulfilment `READY`, invoice issued.
   **COD:** *nothing happens.* After 15 min Inventory expires the hold → Orders `FAILED` → shipment cancelled (finding **BIZ-01**).
   **INSTALLMENT_\*:** order parks in `PENDING_FINANCE_APPROVAL`; nothing approves it; hold expires → `FAILED` (finding **BIZ-05**).

### 2.4 Architectural observations

- **Service boundaries are mostly sensible** for a marketplace, but granularity is high for the team/traffic implied (19 services, 19 databases, 16 topics). `cart` is unused, `order-processing` duplicates order state, and `commissions`/`settlements` could be one finance service. This is not a launch blocker; consolidation can wait.
- **No shared module for repeated code**: every service re-implements `normalizedPaymentMethod`, cursor encode/decode, `requireAdmin`, `connect`, migration-on-boot and outbox insert. Divergence already exists (catalog's `requireAdmin` vs `httpx.IsPlatformAdmin`; fulfilment accepts a `FULFILMENT` role that identity never issues).
- **Two price authorities**: catalog (listing price) and pricing (`POST /v1/prices` admin override). Whichever event is processed last wins; the storefront displays the catalog price while checkout charges the pricing price.
- **Projections drift without reconciliation**. Live: catalog has 28 published products, search 35 rows, pricing 41 rows; 7 product IDs (`own-01`, `partner-01..04`, …) exist in pricing and search but **not in catalog at all**.

---

## 3. Testing strategy and coverage

### 3.1 What was run

| Check | Result |
|---|---|
| `gofmt -l` | clean |
| `go vet ./...` | clean |
| `go test ./...` | **all packages pass** |
| `go test -race` | **not run** — no C compiler on the audit machine (CI does not run `-race` either) |
| `go test -cover` | see table below |
| `web: npm test` | 10/10 pass (request limits, category tree, price formatting, security headers) |
| `web: npm run lint`, `tsc --noEmit` | clean |
| `web: npm audit --omit=dev` | 0 vulnerabilities |
| `govulncheck` | **not run** — tool not installed; not in CI |
| Load: `tests/performance` on `GET /v1/products?limit=24`, 400 req, c=20 | 470 req/s, p50 33 ms, p95 104 ms, p99 161 ms, 0 failures (dev laptop) |
| `tests/compose-smoke.ps1` | not run (it mutates databases directly) |

### 3.2 Coverage (statement %)

| Package | % | | Package | % |
|---|---|---|---|---|
| orders | **6.5** | | gateway | 45.2 |
| inventory | **1.1** | | search | 39.0 |
| checkout | **3.1** | | invoicing | 27.0 |
| payments | 18.0 | | analytics | 23.3 |
| pricing | 7.9 | | catalog | 19.2 |
| fraud | 8.4 | | identity | 12.9 |
| fulfilment | 8.7 | | commissions | 12.5 |
| notifications | 2.1 | | sellers | 3.1 |
| reviews | 1.8 | | **settlements** | **0 (no tests)** |
| cart | 6.7 | | platform/eventbus | 16.2 |
| platform/idempotency | 7.1 | | platform/httpx | 86.3 |

Existing tests are almost entirely **pure-function tests** (state-transition tables, validators, cursor encoding). Every SQL statement, every consumer handler and every HTTP handler that touches the DB is untested.

### 3.3 Missing tests (by type)

| Type | Gap | Priority |
|---|---|---|
| **Integration (DB)** | No test runs a migration or a query. Add `testcontainers-go` (Postgres) suites per service: migrations apply twice idempotently, each handler's SQL, unique-constraint behaviour. | P1 |
| **Consumer/saga** | No test feeds events through Orders/Inventory/Payments handlers. Add table-driven tests that replay event sequences (incl. out-of-order and duplicate delivery) against a real DB and assert final state + outbox contents. | P1 |
| **End-to-end** | Compose smoke exists but is manual, Windows/PowerShell-only, reads secrets from containers, writes DB rows directly, and is not in CI. Convert to a CI job (Linux) that drives only public APIs. Add Playwright for storefront checkout, seller listing, admin moderation. | P1 |
| **Authorization** | No test asserts that a non-admin / other customer / direct-to-service caller is rejected. Add a matrix test per route (anon, customer A, customer B, seller, admin, missing gateway secret). | **P0** (would have caught SEC-01..03) |
| **Contract** | `contracts/events_test.go` checks envelope only. Add JSON-schema or golden-file tests for each event payload; consumer-driven contract tests for the storefront ↔ gateway API. | P2 |
| **Concurrency/race** | Enable `-race` in CI (Linux runner has gcc). Add tests for concurrent reservation of last unit, concurrent checkout with same idempotency key, concurrent capture + expiry. | P1 |
| **Migration** | Test that every migration is re-runnable, and that upgrade from previous release schema succeeds with data present. | P1 |
| **Load/stress** | Harness only does one GET endpoint. Add k6/vegeta scenarios for login, search, quote+checkout, and Kafka consumer throughput with lag measurement. | P2 |
| **Security** | Add `govulncheck`, `gosec`, `npm audit`, container image scanning (Trivy) to CI. | P1 |
| **Resilience** | Kill Postgres/Kafka/Redis mid-flow (toxiproxy or Compose stop) and assert no lost/duplicated orders and no DLQ for transient faults. | P1 |
| **Storefront** | No component tests; no tests for checkout form, cart provider merge logic, API route validation. | P2 |

**Unreliable/misleading assertions observed:** `orders/main_test.go` includes a `"SHIPPED"` status case that the system never produces; `idempotency/store_test.go` tests only the in-memory `Store`, which production never uses (7.1 % coverage of the real `ReplayOrReserve`). `go test ./...` also descends into `web/node_modules/flatted/golang` (module-boundary leak).

---

## 4. Bugs, vulnerabilities and technical debt

Severity key — **P0** blocks production · **P1** fix before launch · **P2** important · **P3** future.
Type key — **BUG** defect · **VULN** security vulnerability · **DEBT** technical debt · **GAP** missing capability.

### 4.1 Security

#### SEC-01 — Internal services trust identity headers from any caller · P0 · VULN
- **What:** Downstream services authorise purely on `X-Customer-ID` / `X-Principal-Role` headers. Only `identity /v1/auth/introspect`, `sellers /internal/seller/resolve` and `pricing POST /v1/prices` verify `X-Gateway-Auth`. Compose only passes `AUTH_GATEWAY_SECRET` to catalog, pricing, identity, sellers, gateway. In addition, the gateway's `Director` attaches the shared secret to **every** upstream request, so every service (and anything that logs headers) learns it.
- **Where:** all `services/*/cmd/*/main.go` handlers (e.g. `catalog/main.go:929`, `payments/main.go:394,595`, `settlements/main.go:95,129`, `inventory/main.go:133`); `gateway/main.go:497-502`.
- **Why it matters:** Any pod/container on the network (a compromised dependency, an SSRF, a debug shell) can approve sellers, publish listings, issue refunds, create payout batches or read any customer's orders by setting two headers. There are no NetworkPolicies or mTLS to compensate.
- **Fix:** Replace the shared static header with a **signed, short-lived principal token** minted by the gateway (e.g. Ed25519-signed JWT with `sub`, `role`, `exp` ≤ 60 s, `aud=<service>`), verified by a shared `httpx.RequirePrincipal` middleware in every service. Strip any inbound `X-Customer-ID`/`X-Principal-Role` at every service unless the token verifies. Stop forwarding the gateway secret. In Kubernetes add default-deny NetworkPolicies (only gateway → services; service → its DB). Longer term: mTLS via a mesh.
- **Verify:** Authorization matrix test: call each service directly (bypassing gateway) with forged headers → expect 401. `kubectl exec` from a non-gateway pod → connection refused by NetworkPolicy.

#### SEC-02 — Client-priced order placement (`POST /v1/orders`) · P0 · VULN
- **What:** The legacy endpoint accepts `totalMinor`, `productId`, `quantity`, `merchantId`, `merchantName`, `merchantType` from the request body and persists them without consulting pricing or catalog. It is publicly routed (`/v1/orders`).
- **Where:** `services/orders/cmd/orders/main.go:100-184`; `gateway/main.go:132`.
- **Why it matters:** A customer can order any product for 1 cent; the order flows to inventory, fraud and payment with the forged total. Because commissions read `OrderPlaced` lines, a seller account can place an order with `merchantId=<self>` and `totalMinor=10^12` and receive that payable balance (see BIZ-02).
- **Fix:** Delete the handler (the storefront only uses quote → checkout). If a direct-order API is needed, accept only a `quoteId` and derive everything server-side.
- **Verify:** `POST /v1/orders` returns 404/405; integration test that the only way to create an order is via a consumed quote.

#### SEC-03 — Unauthenticated inventory reservation · P0 · VULN
- **What:** `POST /v1/reservations` has no authentication and is routed publicly. It decrements stock for an arbitrary `orderId` for 15 min and emits `ReservationMade`.
- **Where:** `inventory/main.go:356-372`; `gateway/main.go:135`. Live probe: anonymous request reached body validation (HTTP 400), not an auth check.
- **Why it matters:** (1) A script can keep every product out of stock indefinitely. (2) Each fake `ReservationMade` refers to a non-existent order; the Orders consumer fails `SELECT ... FOR UPDATE` (no rows), retries 5× with backoff (~15 s per message) and then DLQs. A few hundred requests stall real order processing for hours because the topic has one partition.
- **Fix:** Remove the HTTP endpoint (reservations are created from `OrderPlaced` only) and remove the gateway route. In Orders, treat "order not found" for inventory events as a non-retryable skip with a metric.
- **Verify:** Route returns 404; consumer test feeding a `ReservationMade` for an unknown order commits without retries.

#### SEC-04 — Rate limits shared site-wide (keyed on web container IP) · P0 · BUG/VULN
- **What:** All storefront traffic reaches the gateway from the Next.js server. Route handlers forward the cookie but not the client IP, and `GATEWAY_TRUSTED_PROXY_CIDRS` is empty. The gateway therefore keys every limit on the web container's IP.
- **Where:** `gateway/main.go:232-249, 362-393`; all `web/app/api/**/route.ts` (no `X-Forwarded-For`). Live: after one storefront search, the only Redis key was `shopclass:ratelimit:search:ip:172.18.0.13` (= web container).
- **Why it matters:** The whole site gets **10 login/register/verify requests per minute** and 120 searches per minute in total. Ten bad logins per minute from one attacker lock out every customer; normal traffic will exceed it at launch.
- **Fix:** Have the storefront forward the real client IP (from the TLS-terminating proxy's header) as `X-Forwarded-For`, set `GATEWAY_TRUSTED_PROXY_CIDRS` to the web tier's CIDR, and key auth limits on **IP + normalised email** (plus a per-account failure counter with exponential lockout).
- **Verify:** Integration test: 11 logins from IP A are limited while IP B succeeds; Redis keys show distinct client IPs.

#### SEC-05 — OAuth account pre-hijacking · P1 · VULN
- **What:** On first social sign-in, if a user row with the same email exists, identity links the provider and sets `verified_at`, but leaves the **existing password hash and sessions** intact. Facebook emails are treated as verified whenever present.
- **Where:** `identity/oauth.go:434-479, 407`.
- **Why it matters:** An attacker registers `victim@gmail.com` with their own password (unverified). The victim later uses "Sign in with Google"; the account becomes verified and the attacker's password now logs into the victim's account.
- **Fix:** When linking to an account whose `verified_at IS NULL`, rotate the password hash to a random value and revoke all sessions (or refuse linking and require email verification first). Do not treat Facebook email presence as verified for linking; require explicit confirmation for linking an existing account.
- **Verify:** Test: create unverified password account → OAuth sign-in with same email → old password login fails; old sessions revoked.

#### SEC-06 — Development capture webhook enabled in every environment · P1 · VULN
- **What:** `POST /v1/provider-webhooks/captured` marks any order's payment `CAPTURED` given `HMAC(PAYMENT_WEBHOOK_SECRET, orderId.providerReference)`. No amount, no timestamp, no environment guard, publicly routed. The smoke test reads the secret from the running container to use it.
- **Where:** `payments/main.go:80, 287-316, 920-924`.
- **Why it matters:** Anyone who obtains one static secret can mark arbitrary orders paid (goods shipped without payment). It is also currently the *only* way COD orders reach `PAID`, which masks BIZ-01.
- **Fix:** Register the route only when `PAYMENTS_DEV_WEBHOOK=true` and refuse to start with it in production (as identity does for dev tokens). Remove `/v1/provider-webhooks/captured` from the gateway in production.
- **Verify:** Production config start-up test; route returns 404 with default config.

#### SEC-07 — Public analytics event stream · P1 · VULN
- **What:** `GET /v1/analytics/events` (and `/popular-products`) have no auth; publicly routed.
- **Where:** `analytics/main.go:68` handler `list`; `gateway/main.go:140`. Live: anonymous request returned 500 events including checkout/order/fulfilment event types, aggregate keys and correlation IDs.
- **Why it matters:** Leaks order volumes, order/checkout IDs, timing and internal topology to competitors and attackers.
- **Fix:** Require admin principal on `/events`; keep `/popular-products` public but only expose aggregated product IDs.
- **Verify:** Anonymous `GET /v1/analytics/events` → 401.

#### SEC-08 — CSRF defence relies solely on `SameSite=Lax` · P2 · VULN
- **What:** The gateway's Origin check (`validCookieMutationOrigin`) never sees the browser's `Origin` because Next.js route handlers don't forward it, and it allows requests with no Origin. The Next.js handlers perform no Origin/CSRF check themselves.
- **Where:** `gateway/main.go:466-485`; `web/app/api/**`.
- **Why it matters:** Protection currently rests on browser `SameSite=Lax` behaviour alone (which permits top-level GETs and has historical exceptions).
- **Fix:** Add an Origin/`Sec-Fetch-Site` check in `web/proxy.ts` for non-GET `/api/*` requests, and forward `Origin` to the gateway.
- **Verify:** Cross-origin POST to `/api/orders/x/cancel` → 403.

#### SEC-09 — Identity hardening gaps · P2 · VULN
- Login timing reveals account existence (no Argon2 work for unknown emails, `main.go:327-331`); registration returns 409 "email already registered" (`main.go:244-246`). → Run a dummy hash on miss; return 202 uniformly on register and send "you already have an account" email.
- Gateway-secret comparison uses `!=` (`identity/main.go:723`, `sellers/main.go:312`) → `subtle.ConstantTimeCompare`.
- Argon2id `m=19 MiB` per attempt with no concurrency bound — combined with SEC-04 a small number of clients can exhaust memory. → Semaphore around hashing.
- Verification tokens travel in plaintext through Kafka (`commerce.notifications.v1`, 30-day retention) and the notifications DB (`identity/main.go:267`). → Keep tokens out of events; let notifications render from a template with a short-lived reference, or encrypt the body.
- No session listing/revocation UI, no idle timeout, expired sessions/verification tokens never deleted.

#### SEC-10 — Sensitive data on the client · P2 · VULN
- Checkout contact + address are saved to `localStorage` (`shopclass-checkout-profile`) with "remember" defaulted **on** for guests (`checkout-form.tsx:74, 289-306`). Guest order credentials (the idempotency key) are also in `localStorage` (`cart-provider.tsx:259-300`). Any XSS or shared device exposes them; CSP still allows `'unsafe-inline'` scripts.
- **Fix:** Default "remember" off; consider sessionStorage; move to nonce-based CSP.

#### SEC-11 — Container/runtime hardening · P2 · VULN
- `web/Dockerfile` runs as root (no `USER`); `X-Powered-By: Next.js` exposed (`poweredByHeader: false`); images not pinned by digest; no read-only root FS; internal gRPC is plaintext (`grpcx.go:38`).

### 4.2 Business logic and data integrity

#### BIZ-01 — Cash-on-delivery orders cannot be fulfilled · P0 · BUG
- **What:** For COD, Payments creates a `PENDING` payment and nothing ever captures it. Inventory holds expire after 15 minutes without `PaymentCaptured`; Orders then marks the order `FAILED` and Fulfilment cancels the shipment. Fulfilment only advances to `READY` on `OrderPaid`, so even a longer hold would not ship a COD order.
- **Where:** `payments/main.go:153-206` (no COD path); `inventory/main.go:424, 675-771` (15-min expiry); `orders/main.go:438-471`; `fulfilment/main.go:695-738`.
- **Evidence (local DB):** COD orders: 28 `PAID` (all via the dev capture webhook in smoke tests, ~0 min), 14 `FAILED` (9 fraud-ALLOW orders failed by expiry, 2 fraud-REVIEW, 3 DENY), 11 `REFUND_REQUESTED`.
- **Why it matters:** COD is the default and currently the only enabled payment method; no real customer order would ever ship.
- **Fix:** Model COD explicitly: on `PaymentRequested` with method COD, Payments records an **authorised-on-delivery** payment and emits a `PaymentAuthorized`/`OrderConfirmed`-type event; Inventory converts the hold to a long-lived allocation; Orders moves to `CONFIRMED` and emits an event fulfilment treats as ship-eligible. Capture happens when the courier records `DELIVERED` + cash collected (new `CODCollected` from fulfilment/courier reconciliation). Add cash-reconciliation reporting.
- **Verify:** E2E: COD checkout → shipment `READY` without any webhook → mark delivered → payment `CAPTURED`, invoice issued, commission becomes payable.

#### BIZ-02 — Seller earnings credited at order placement, never reversed · P0 · BUG
- **What:** Commissions computes payable on `OrderPlaced`; Settlements immediately adds it to `available_minor`. No consumer handles `OrderFailed`, `OrderCancelled`, refunds or returns.
- **Where:** `commissions/main.go:122-170`; `settlements/main.go:186-231`.
- **Why it matters:** Admins can pay sellers for orders that were never paid, were cancelled or refunded. With SEC-02 it becomes direct fraud.
- **Fix:** Accrue as **pending** on `OrderPaid` (or delivery for COD); move to **available** after the return window closes; post reversing ledger entries on cancel/refund/return (`entry_type` `REVERSAL`). Make balances a derived sum of ledger entries rather than a mutable counter; add a nightly ledger-vs-balance reconciliation job.
- **Verify:** Saga test: place → fail → balance unchanged; paid → refunded → reversal entry; payout blocked while pending.

#### BIZ-03 — Sellers cannot manage listings from the storefront · P0 · BUG
- **What:** `web/app/api/seller/[...path]/route.ts` only forwards edit/submit for IDs matching a dashed UUID regex, but catalog IDs are 32-char hex (`platform/ids/ids.go`). Live: `POST /api/seller/products/07cf668a…89ee0/submit` → 404 at the proxy; a UUID-shaped ID reaches the backend (403).
- **Also:** Sellers cannot set stock (`PUT /v1/stock` is admin-only, `inventory/main.go:132-149`), cannot see their orders, shipments, commissions or balance (seller dashboard returns only the profile, `sellers/main.go` `dashboard`).
- **Why it matters:** The marketplace's supply side does not work without platform staff doing everything by hand.
- **Fix:** Validate IDs with `^[0-9a-f]{32}$` (or share the format from one place). Add seller-scoped APIs: stock per own SKU, orders/shipments containing own lines, ledger/balance, payout history.
- **Verify:** Playwright seller journey: create → edit → submit → admin approve → set stock → sees incoming order.

#### BIZ-04 — Fraud review always loses the inventory hold · P1 · BUG
- **What:** Orders sent to `REVIEW` keep a 15-minute hold; admin review must complete within that window or the order fails. Separately, Fraud **silently skips** any `OrderPlaced` older than 15 minutes (`fraud/main.go:290-292`), leaving the order `PENDING` forever (it then fails on expiry) — i.e. any Fraud outage > 15 min fails every order in that window.
- **Evidence:** 2 local orders with `fraud_decision=REVIEW` ended `FAILED`.
- **Fix:** Extend the hold while in review (inventory command/event `ExtendReservation`), or allocate after review. Never skip stale events; assess late and let Orders decide. Add an SLA alert for review queue age.
- **Verify:** Saga test with review taking 30 min → order proceeds after ALLOW.

#### BIZ-05 — Installment payments offered but not implemented · P1 · GAP
- `INSTALLMENT_NLB/RAIFFEISEN/TEB/PROCREDIT` are selectable in the checkout UI (`checkout-form.tsx:210-214`) and accepted by all services, but no workflow leaves `PENDING_FINANCE_APPROVAL`; every such order fails after 15 min.
- **Fix:** Hide these options behind a feature flag until a bank-approval integration exists.

#### BIZ-06 — Payment amount never verified end-to-end; double capture is dead-lettered · P1 · BUG
- `PaymentCapturedData` carries no amount/currency (`contracts/events.go:209-213`), so Orders cannot verify the captured amount. RaiAccept checks the amount inside Payments (good), but the dev webhook does not.
- A second, different capture for an already-`PAID` order returns an error in the Orders consumer (`orders/main.go:779-783`) → retried → DLQ. The customer has been charged twice and nothing requests a refund.
- **Fix:** Add `amountMinor`/`currency` to `PaymentCaptured`; Orders compares to `total_minor`. Convert conflicting capture into `OrderPaymentCompensationRequired` (refund the second payment) instead of an error.

#### BIZ-07 — Duplicate product lines silently lose the checkout · P1 · BUG
- Pricing accepts the same `productId` twice in one quote (`pricing/main.go:368-379` dedupes only for the price lookup). Orders' `order_lines` PK is `(order_id, product_id)` → insert fails → consumer retries → **DLQ**. The customer sees "checkout started" and no order is ever created.
- **Fix:** Reject or merge duplicate lines in pricing; validate again in checkout.

#### BIZ-08 — Inventory overwrite causes overselling · P1 · BUG
- `PUT /v1/stock` sets `available_quantity` absolutely (`inventory/main.go:143`). If an admin sets 10 while 3 units are held, the later release adds 3 back → 13 sellable units for 10 physical.
- Any DB error during reservation (e.g. statement timeout) is treated as "insufficient stock" and permanently fails the order (`inventory/main.go:406`).
- **Fix:** Track `on_hand` and `reserved` separately (available = on_hand − reserved), expose delta adjustments with reason codes and an audit log; distinguish `pgx.ErrNoRows` from other errors.

#### BIZ-09 — Refunds, returns and cancellations are incomplete · P1 · GAP
- Refunds exist only for RaiAccept and only as an admin API; no UI, no COD refund path, no partial-line refunds.
- Approving a return (`fulfilment/main.go:480-522`) triggers **no refund, no restock and no seller debit**.
- Cancelling a paid order is not supported; refunded orders do not restore stock; `PaymentRefunded` with remaining balance flips the order back to `PAID` without emitting `OrderPaid` (inconsistent state).
- **Fix:** Model a return/refund saga: `ReturnApproved` → `RefundRequested` (method-specific) → `PaymentRefunded` → inventory restock decision → ledger reversal → credit note.

#### BIZ-10 — Pricing, tax and shipping · P1 · GAP
- Totals contain merchandise only: **no VAT, no shipping fee, no discounts/coupons, no rounding policy**. Kosovo VAT (18 %/8 %) must be shown and invoiced.
- Zero-price listings are accepted (`catalog/main.go:680`), any 3-letter currency is accepted, and catalog vs pricing can disagree (Section 2.4).
- **Fix:** Add tax category on products, a tax calculation step in pricing, shipping rate rules (by seller/city/weight), promotion engine (can be minimal), and a single price authority (catalog publishes, pricing projects; remove the admin override or make it publish back to catalog).

#### BIZ-11 — Invoicing is not legally usable · P1 · GAP
- Invoice numbers are `SC-<year>-<random hex>` (`invoicing/issuance.go:94`) — not sequential/gap-free; no VAT breakdown, no seller identity (marketplace invoices must be issued by the seller of record), no credit notes for refunds, no fiscalization (acknowledged in README).
- **Fix:** Per-issuer sequential numbering (DB sequence per issuer/year inside the issuing transaction), VAT lines, seller-of-record data, credit notes, fiscal adapter.

#### BIZ-12 — Customer notifications missing · P1 · GAP
- Only three emails exist: verification, back-in-stock, invoice issued. **No order confirmation, payment failure, shipment dispatched/delivered, cancellation or refund emails**; nothing to sellers (new order) or admins (review queue).
- Email subjects contain non-ASCII Albanian characters without RFC 2047 encoding (`notifications/main.go:235`) — will render garbled in many clients; plain-text only.
- **Fix:** Template-based notification service consuming domain events; `mime.QEncoding` for headers; HTML + text multipart; unsubscribe for non-transactional mail.

#### BIZ-13 — Account management gaps · P1 · GAP
- No **password reset**, no **resend verification email**, no email change, no account deletion / data export (GDPR / Kosovo Law 06/L-082), no admin role-management API (roles only via SQL), no MFA for admins.

#### BIZ-14 — Marketplace fulfilment model · P1 · GAP
- One shipment per order even when lines belong to several sellers; courier hard-coded `"ShopClass COD"`; random tracking numbers; no courier integration, shipping labels or delivery-date promise.
- Fulfilment status updates accept a `FULFILMENT` role identity never issues (`fulfilment/main.go:231`); only admins can move shipments; sellers cannot mark dispatch.
- **Fix:** Split orders into seller sub-orders (or shipments per seller), seller-scoped fulfilment API, courier adapter interface.

#### BIZ-15 — Reviews can be posted without buying · P2 · BUG
- `verified_purchases` is populated from `OrderPlaced` (`reviews/main.go:278-299`), so placing and cancelling an order grants a "verified" review. No rating aggregates are exposed.
- **Fix:** Record purchase on `OrderPaid` (or delivered); remove on refund.

#### BIZ-16 — Boot migration rewrites catalog data · P1 · BUG
- `catalog/migrations/001_initial.sql` runs on every start: it **deletes** products with SKU `checkout-smoke-%` and **upserts** six blocks of seed products (third-party brand names, descriptions and hot-linked images from brand websites) with `ON CONFLICT DO UPDATE`, overwriting any admin/seller edits on each restart.
- **Fix:** Move seed data to a separate, dev-only seeding command; never mutate business rows from schema migrations; review image/brand licensing before publishing scraped content.

#### BIZ-17 — Smaller correctness issues · P2 · BUG
- Checkout calls `UseQuote` (remote commit) before committing its own transaction (`checkout/main.go:280-311`); a timeout or commit failure leaves the quote consumed and the customer stuck with 409s.
- Checkout `status` never moves past `STARTED`; `/v1/checkouts/{id}` is misleading.
- SKU is globally unique across all sellers (`catalog migrations:3`) — one seller's SKU blocks another's.
- Editing any field of a published listing (e.g. fixing a typo) unpublishes it pending re-review.
- Seller suspension cannot be reversed; seller name changes don't propagate to listings.
- Guest identity is derived from the checkout idempotency key (`gateway/main.go:287-299`): fraud velocity rules never trigger for guests (new customer ID per checkout), and README states checkout requires sign-in while guests can in fact check out.

### 4.3 Reliability and messaging

#### REL-01 — Transient failures are dead-lettered after ~15 s · P1 · BUG
- `eventbus.Consume` retries a message 5 times (1+2+4+8 s) in-line and then publishes it to the DLQ and **commits the offset**. A brief Postgres failover or lock contention therefore skips saga events permanently (e.g. a lost `PaymentCaptured` leaves a paid order unpaid).
- No distinction between poison (malformed) and transient (DB/network) errors; DLQ replay is manual; the DLQ alert metric is a process-local counter that resets on restart.
- **Evidence:** `commerce.catalog.v1.dlq` holds **25 un-replayed messages** (`null value in column "image_urls" of relation "search_products"`). The source bug appears fixed (`search/main.go:799`), but the products those events describe were never re-projected.
- **Fix:** Retry transient errors indefinitely with capped backoff (pause partition, keep readiness down, alert on lag); DLQ only errors classified as permanent (`errors.As(err, &PermanentError{})`, JSON decode failures). Add a DLQ dashboard + runbook; replay the existing catalog DLQ.
- **Verify:** Stop Postgres for 2 minutes during checkout → no DLQ messages, orders complete after recovery.

#### REL-02 — Outbox relay design limits · P2 · DEBT
- The relay holds a DB transaction (and row locks) open while publishing to Kafka for up to 10 s, and constructs new Kafka writers for every 500 ms batch (`platform/eventbus/outbox.go`). One permanently unpublishable record (e.g. > broker `message.max.bytes`) blocks its topic/key forever.
- Published outbox rows are never deleted except in Payments; `processed_events`, `idempotency_records`, `quotes`, `sessions`, `verification_tokens`, `oauth_states` (partially) grow unbounded.
- **Fix:** Claim rows (`UPDATE … SET claimed_until`) in a short tx, publish outside it, mark published after; reuse long-lived writers; add a retention job per service.

#### REL-03 — Schema migrations are unversioned and destructive on boot · P1 · DEBT
- Every service runs one `CREATE … IF NOT EXISTS` / `ALTER … ADD COLUMN IF NOT EXISTS` script on every start. Several scripts **drop and re-add constraints each boot** (`orders` status check, `settlements` primary key) — taking `ACCESS EXCLUSIVE` locks and full-table validation on every deploy and racing between replicas. Orders and checkout **drop their unique idempotency constraints**; Orders' checkout dedupe then relies on an unindexed `SELECT … WHERE idempotency_key=$1` (sequential scan per event).
- **Fix:** Adopt a versioned migration tool (goose/atlas/golang-migrate) run as a one-shot job before rollout, with expand/contract discipline; add `UNIQUE (checkout_id)` on orders.
- **Verify:** Migration CI job applies all migrations to an empty DB and to the previous release's schema with data.

#### REL-04 — Gateway timeout breaks payments and OAuth · P1 · BUG
- Gateway transport `ResponseHeaderTimeout: 2s` for all routes (`gateway/main.go:171`). `POST /v1/payments/{id}/raiffeisen-session` makes up to three sequential bank calls (15 s client timeout each); admin refunds make three; the OAuth callback allows 12 s for token exchange. The gateway returns 503 while Payments continues, leaving the payment in `CREATING_ORDER/CREATING_SESSION` and the customer seeing "requires merchant reconciliation" on retry.
- **Fix:** Per-route timeouts (e.g. 20 s for payment/OAuth routes), and make session creation asynchronous/resumable.

#### REL-05 — No circuit breaking or bulkheads on synchronous calls · P2 · DEBT
- Catalog → sellers (per seller request, new `http.Client` each time), checkout → pricing, gateway → identity introspection (every request with a cookie; no caching). An identity slowdown degrades every authenticated request.
- **Fix:** Short-TTL principal cache in gateway (or signed session tokens, see SEC-01); shared clients with circuit breakers.

#### REL-06 — Single-partition topics serialise all processing · P2 · DEBT
- Every topic has 1 partition; consumers process one message at a time with in-line retries. Throughput per consumer group is bounded by one goroutine, and any slow/failing message head-of-line-blocks the whole topic (amplifies SEC-03 and REL-01).
- **Fix:** 6–12 partitions per topic keyed by aggregate ID; replicas per consumer group; per-key ordering is preserved.

---

## 5. Architectural weaknesses and recommended improvements

Ordered by value. None requires a rewrite.

1. **Signed internal identity + network policy** (SEC-01). Highest risk reduction per line of code.
2. **One payment-method state machine** shared by Orders/Payments/Inventory/Fulfilment, explicitly covering COD, card, installments, partial refunds and late captures. Today each service encodes payment-method knowledge independently (`normalizedPaymentMethod` ×4).
3. **Ledger-first finance**: commissions + settlements as an append-only double-entry ledger with pending/available states, reversals and reconciliation against payments. Merge into one `finance` service.
4. **Consumer error taxonomy** (REL-01) in `platform/eventbus`: `Permanent` vs transient, pause-on-transient, DLQ only permanent, replay tooling with idempotent re-processing, per-consumer lag SLOs.
5. **Versioned migrations as a deploy step** (REL-03).
6. **A shared service kit** in `platform/`: principal middleware, cursor pagination, admin guard, DB connect-with-retry, migration runner, outbox insert helper, retention job. Removes ~30 % of duplicated code and the drift seen today.
7. **Projection reconciliation**: periodic job comparing catalog published set vs pricing/search/inventory; alert and auto-repair (re-emit `ProductPublished/Unpublished`).
8. **Consolidate low-value services** later: drop or adopt `cart` (server carts are useful for cross-device), fold `order-processing` into Orders' read model, fold `analytics` raw-event table into a proper warehouse sink.
9. **API versioning & contracts**: publish OpenAPI for the gateway surface and JSON Schemas for events; add contract tests in CI.

---

## 6. Missing e-commerce features (by domain)

| Domain | Present & working | Present but broken | Missing |
|---|---|---|---|
| Accounts | Register, verify, login, logout, profile, addresses, password change, OAuth | OAuth linking (SEC-05) | Password reset, resend verification, email change, deletion/export, MFA, admin role management |
| Catalog & search | Listings, moderation, homepage CMS, search with facets, typeahead | Seller edit/submit via UI (BIZ-03); products without images missing from search until DLQ replay | Variants (size/colour), product attributes per category, bulk import, media upload (only external URLs), SEO slugs |
| Cart & checkout | Client cart, quote, idempotent checkout, guest checkout | Duplicate lines (BIZ-07); quote consumption (BIZ-17) | Server cart sync, shipping/tax/discounts in total, address validation, order summary review step with authoritative totals |
| Inventory | All-or-nothing multi-line holds, expiry, back-in-stock alerts | Absolute overwrite (BIZ-08); hold vs review (BIZ-04) | Seller stock management, warehouses/locations, low-stock alerts, audit trail |
| Orders | Saga, cancel window, status projection | COD (BIZ-01), installments (BIZ-05), client-priced endpoint (SEC-02) | Seller sub-orders, order editing, customer support tooling, order notes |
| Payments | RaiAccept hosted page with server-side verification, refunds (card), reconciliation queue | Amount propagation, double capture (BIZ-06), gateway timeout (REL-04) | COD lifecycle, installments, payment retry/change method, chargeback handling, settlement reconciliation with bank reports |
| Sellers | Application, approval, suspension, directory | Listing management (BIZ-03) | KYC/KYB, bank details, seller orders/fulfilment, earnings dashboard, payouts execution, seller staff, reinstatement |
| Shipping | Shipment record, admin status transitions, returns request/approve | Return approval has no effect (BIZ-09) | Rates, courier integration, labels, per-seller shipments, delivery ETA, COD cash reconciliation |
| Notifications | Durable SMTP delivery with retries/dead state | Subject encoding | Order lifecycle emails, seller/admin notifications, SMS, templates |
| Reviews | Submit, moderate, list | Eligibility (BIZ-15) | Aggregated ratings, helpfulness, seller ratings, abuse reporting |
| Finance | Commission entries, ledger table, payout batch creation | Accrual timing & reversals (BIZ-02) | Payout execution/status, invoices per seller, VAT, credit notes, financial reporting |
| Admin | Seller/listing moderation, fraud queue, returns queue, payment reconciliation API, homepage editor | — | Audit log of admin actions, user management, order search/support console, refunds UI, dashboard KPIs |

---

## 7. Performance and scalability

| ID | Finding | Where | Sev | Fix |
|---|---|---|---|---|
| PERF-01 | Orders' checkout consumer dedupes with `SELECT id FROM orders WHERE idempotency_key=$1` — no index after the unique constraint was dropped → seq scan per checkout. | `orders/main.go:849`, migration line 11 | P2 | `CREATE UNIQUE INDEX ON orders(checkout_id)`; dedupe on it |
| PERF-02 | Session introspection = 1 extra HTTP hop + 2 queries for every cookie-bearing request. | `gateway/main.go:215-222`, `identity/main.go:722-740` | P2 | Cache principal for 30–60 s keyed by session hash; or signed tokens |
| PERF-03 | Unbounded / unpaginated admin queries: pending listings, sellers list, commissions (LIMIT 100 only), returns (LIMIT 100), analytics (500). | catalog `pendingListings`, sellers `list`, etc. | P2 | Keyset pagination everywhere |
| PERF-04 | Search ranking computes `ts_rank`, `similarity` and `word_similarity` over all `ILIKE '%q%'` matches before LIMIT; fine at 35 rows, linear at 100k. | `search/main.go:203-245` | P2 | Benchmark at target catalog size; consider OpenSearch/Meilisearch when > ~200k SKUs |
| PERF-05 | Outbox relay re-creates Kafka writers every batch; `NOT EXISTS` ordering subquery per row. | `platform/eventbus/outbox.go` | P2 | Long-lived writers; claim/publish split (REL-02) |
| PERF-06 | Unbounded growth tables (REL-02) will degrade index performance and backups. | most services | P2 | Retention jobs |
| PERF-07 | Single partition per topic (REL-06). | Compose `kafka-init` | P2 | Partitions + replicas |
| PERF-08 | Catalog creates a new `http.Client` per seller resolution. | `catalog/main.go:740,1031` | P3 | Shared client |
| PERF-09 | Every service opens up to 10 DB connections ×19 services + relays/consumers; no PgBouncer. | `dbx/pool.go` | P3 | Size per service; pooler in production |

Measured baseline (dev laptop, through gateway, no auth): `GET /v1/products` 470 req/s, p95 104 ms. Login throughput was not measured (it would trip the global limit, SEC-04).

---

## 8. Infrastructure and deployment

| ID | Finding | Sev | Fix |
|---|---|---|---|
| INF-01 | **No persistent volumes** for any of the 19 Postgres containers or Kafka in Compose; `docker compose down`/recreate loses all data. Only Prometheus has a volume. | P0 (if Compose is used anywhere beyond a laptop) | Managed Postgres (or StatefulSets with PVCs) and managed Kafka for production |
| INF-02 | **Kubernetes: only `gateway.yaml`** (image `:latest`, no securityContext, no PDB/HPA). Helm chart has **no templates**. No manifests for 19 services, secrets, config, migrations jobs, ingress/TLS, NetworkPolicies. | P0 | Write Helm chart/Kustomize overlays per service; External Secrets; Ingress with TLS; NetworkPolicies; PDB + HPA; migration Jobs |
| INF-03 | Kafka single broker, RF=1, `min.insync.replicas` default; DLQ topics auto-created with RF=1, 1 partition. | P0 for prod | 3 brokers, RF=3, `min.insync.replicas=2`, topics as code |
| INF-04 | **No backup / restore / DR**: nothing for 19 databases, no PITR, no restore drill, no RPO/RTO. | P0 | Managed PITR backups; documented restore runbook tested quarterly; Kafka topic retention ≥ DLQ replay window |
| INF-05 | All DB users share one password (`POSTGRES_PASSWORD`); `sslmode=disable`; Redis without auth/TLS; Kafka PLAINTEXT without ACLs. | P1 | Per-service credentials from a secret manager; TLS everywhere; Kafka SASL + ACLs per producer/consumer |
| INF-06 | **CI** runs gofmt/vet/test and web lint/test/build only. No race detector, no integration/E2E, no `govulncheck`/`npm audit`/image scan, no Docker image build, no SBOM, no deploy pipeline, triggers on every push without branch protection. | P1 | Add jobs: `go test -race`, testcontainers integration, Compose smoke on Linux, govulncheck, Trivy, build & push signed images, staged deploy |
| INF-07 | Observability: no trace exporter (traceparent propagated only), logs only to stdout (no aggregation), Prometheus alerts have **no Alertmanager/receivers**, no business SLO metrics (checkout success, payment capture latency, DLQ depth from Kafka offsets), no dashboards. | P1 | OpenTelemetry SDK + collector, Loki/ELK, Alertmanager → on-call, SLO dashboards (orders/min, failed-order ratio, DLQ depth, consumer lag, outbox age) |
| INF-08 | Repository hygiene: not a git repository at audit time; 20+ screenshots, `.playwright-mcp`, `tmp/`, a populated `.env` and built `.next/` output in the tree. `.env` is git-ignored (good) but contains populated SMTP credentials (OAuth values are empty) — rotate them if this directory has been shared or archived. | P2 | `git init` with history; move artefacts out; secret scanning (gitleaks) in CI |
| INF-09 | Web image runs as root; Go images use unpinned `alpine:3.23`; no `HEALTHCHECK`; no `-trimpath`/version stamping. | P2 | Non-root, digest pins, distroless/static images, build metadata |
| INF-10 | iOS app (`apps/ios`) is a 64-line stub; `web/public/sw.js` service worker caches may serve stale authenticated pages — review cache rules before launch. | P3 | — |

---

## 9. Prioritised roadmap

### Phase 0 — Stop the bleeding (week 1–2) · all P0
1. Delete `POST /v1/orders` and `POST /v1/reservations` HTTP routes (SEC-02, SEC-03).
2. Signed principal tokens + middleware in all services; stop forwarding gateway secret; NetworkPolicies (SEC-01).
3. Forward client IP from web, configure trusted proxies, per-account login limits (SEC-04).
4. Fix seller ID regex; add seller stock endpoint (BIZ-03).
5. Accrue commissions on payment, add reversals, pending→available (BIZ-02).
6. Implement COD lifecycle end-to-end (BIZ-01); hide installment options (BIZ-05).
7. Production infrastructure decision: managed Postgres + Kafka + Redis, backups with PITR, Helm chart for all services (INF-01..04).
8. Authorization matrix test suite in CI (Section 3.3).

### Phase 1 — Launch-ready (weeks 3–8) · P1
- Security: SEC-05 (OAuth linking), SEC-06 (dev webhook), SEC-07 (analytics), SEC-09 items; secrets/TLS (INF-05).
- Reliability: REL-01 consumer error taxonomy + replay current DLQ; REL-03 versioned migrations; REL-04 per-route timeouts; BIZ-16 remove seed data from migrations.
- Business: BIZ-04 fraud/hold interaction; BIZ-06 amount in capture + double-capture compensation; BIZ-07 duplicate lines; BIZ-08 inventory model; BIZ-09 return→refund saga; BIZ-10 VAT + shipping; BIZ-11 invoicing; BIZ-12 order emails; BIZ-13 password reset/resend verification/account deletion; BIZ-14 per-seller fulfilment & seller order view.
- Quality: DB integration tests for Orders/Inventory/Payments/Checkout/Settlements; Compose E2E in CI; `-race`; govulncheck/Trivy (INF-06).
- Operations: OTel tracing, log aggregation, Alertmanager routing, SLO dashboards, runbooks for DLQ replay / payment reconciliation / restore (INF-07).

### Phase 2 — Harden & scale (post-launch, P2)
REL-02 outbox redesign and retention; REL-05 caching/circuit breakers; REL-06 partitions; PERF-01..06; SEC-08 CSRF; SEC-10/11; projection reconciliation; shared service kit; admin audit log; contract tests; load tests for checkout and login.

### Phase 3 — Enhancements (P3)
Product variants, promotions engine, courier integrations, payout execution with bank files, seller staff roles, consolidated finance service, search engine migration if catalog > 200k SKUs, iOS app.

---

## 10. Implementation guidance for the top findings

### 10.1 Signed principal (SEC-01)
```go
// platform/principal: gateway signs, services verify.
type Claims struct{ Sub, Role, Email string; Aud string; Exp int64 }
// gateway: after introspection
tok := principal.Sign(gatewayPrivKey, Claims{Sub: p.CustomerID, Role: p.PrincipalRole, Aud: route.service, Exp: now+60})
req.Header.Set("X-Principal", tok); req.Header.Del("X-Customer-ID"); req.Header.Del("X-Principal-Role")
// every service: mux wrapped with principal.Middleware(pubKey, "orders"),
// which strips X-Customer-ID/X-Principal-Role and re-populates them only from a verified token.
```
Verification: route-matrix test hitting services directly with forged headers.

### 10.2 COD lifecycle (BIZ-01)
- Payments, on `PaymentRequested{method: COD}`: insert payment `status='AUTHORIZED_COD'`, emit `PaymentAuthorized{orderId, amountMinor, currency, method}`.
- Inventory, on `PaymentAuthorized`: confirm reservations (same code path as capture).
- Orders, on `PaymentAuthorized` + inventory confirmed: `status='CONFIRMED'`, emit `OrderConfirmed` (fulfilment ship trigger) — keep `OrderPaid` for actual money receipt.
- Fulfilment, on `DELIVERED` for COD: emit `CashCollected{orderId, amountMinor, collectorRef}`; Payments → `CAPTURED` → `PaymentCaptured` → Orders `PAID` → invoice + commission accrual.
- Update fraud: COD orders above a threshold → review.

### 10.3 Consumer error handling (REL-01)
```go
type Permanent struct{ error }
// in ConsumeWithRetry:
if errors.As(err, &Permanent{}) || isDecodeError(err) { publishDLQ(); commit(); continue }
// transient: exponential backoff capped at 60s, retry forever, set readiness=false after N attempts,
// export consumer_handler_failures_total{topic,group} and alert.
```
Then replay `commerce.catalog.v1.dlq` with `go run ./platform/eventbus/cmd/replay`.

### 10.4 Finance accrual (BIZ-02)
- Commissions consume `OrderPaid` (and `CashCollected` for COD), create entries with `state='PENDING'`, `release_at = delivered_at + return_window`.
- Settlements: `ledger_entries` gets `REVERSAL`; balances computed as `SUM(amount) GROUP BY seller, currency, state`; a scheduler moves PENDING→AVAILABLE; payout batch reads AVAILABLE only.
- Consume `OrderCancelled`, `OrderFailed`, `PaymentRefunded`, `ReturnApproved` → reversals.

### 10.5 Rate limiting behind the storefront (SEC-04)
- In every `web/app/api/**` handler (or a shared `gatewayFetch` helper): `headers.set("x-forwarded-for", clientIp(request))` where `clientIp` trusts only the edge proxy header.
- Compose/K8s: `GATEWAY_TRUSTED_PROXY_CIDRS=<web pod CIDR>`.
- Login limiter key: `auth:ip:<ip>` (20/min) **and** `auth:acct:<sha256(email)>` (5 failures → 15-min lock, email notice).

---

## Appendix A — Verification evidence (local stack, read-only)

| Probe | Result |
|---|---|
| `SELECT payment_method,status,fraud_decision,count(*) FROM orders …` | COD/PAID/ALLOW 28 · COD/FAILED/ALLOW 9 · COD/FAILED/REVIEW 2 · COD/FAILED/DENY 3 · COD/REFUND_REQUESTED/ALLOW 11 |
| `SELECT status,count(*) FROM reservations` | CONFIRMED 43 · EXPIRED 34 · RELEASED 3 |
| DLQ offsets | `commerce.catalog.v1.dlq` = 25; all others 0 |
| DLQ error | 25 × `null value in column "image_urls" of relation "search_products"` |
| Projection counts | catalog published 28 · search 35 · pricing 41 · 7 IDs in pricing/search absent from catalog |
| `GET :8080/v1/analytics/events` (no auth) | 200, 500 records |
| `POST :8080/v1/reservations` (no auth, `{}`) | 400 (handler reached; no auth) |
| `POST :8080/v1/orders` (no auth) | 401 (requires any session — any customer can use it) |
| Rate-limit key after one storefront search | `shopclass:ratelimit:search:ip:172.18.0.13` (web container IP) |
| `POST :3000/api/seller/products/<32-hex id>/submit` | 404 at storefront proxy |
| `POST :3000/api/seller/products/<uuid>/submit` | 403 from backend (proves regex is the blocker) |
| Storefront response headers | CSP (with `'unsafe-inline'`), HSTS, XFO DENY, nosniff, Referrer-Policy, Permissions-Policy, `X-Powered-By: Next.js` |

## Appendix B — Not verified

- RaiAccept flow against the real bank sandbox (no credentials configured); Apple sign-in (`response_mode=query` with name/email scopes is likely rejected by Apple — verify in sandbox).
- `go test -race` (no C toolchain on audit machine).
- `govulncheck` for Go dependencies (tool not installed; nothing downloaded during the audit).
- Behaviour under real Kafka/Postgres failover; multi-replica deployments.
- Email rendering in real clients.
- Storefront build (`npm run build`) was not re-run; the running container was built previously.
