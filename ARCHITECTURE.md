# Architecture Decision Record — Phase 1

## Executive decision

Start with **event-driven microservices**. Deploy independently versioned,
stateless Go services with a Next.js storefront, PostgreSQL databases per
service, Redis, object storage, and a managed Kafka-compatible event platform.
Publish domain events through a transactional outbox and use idempotent consumers
to make at-least-once delivery safe.

The principal trade-off is operational complexity. It is accepted here because
independent deployment, ownership, and scaling are explicit product constraints;
contracts, observability, and local orchestration are therefore first-class.

## Goals and constraints

- Albanian (`sq`) is the default customer language; all customer-facing text is
  internationalized from day one.
- Financial, inventory, and order state must be auditable, correct under retry,
  and recoverable after failure.
- PCI card data must never pass through or be stored by platform services.
- Begin with operational simplicity while retaining a safe growth path.
- Prefer managed infrastructure for stateful components in production.

Non-goals for the first release: marketplace seller workflows, multi-warehouse
optimization, global active-active writes, database sharding, and a service mesh.

## Domain model and ownership

Each module owns its write model and exposes capabilities through application
interfaces. Other modules must not query or write its tables directly.

| Module | Owns | Critical invariants |
|---|---|---|
| Identity | accounts, credentials, sessions, roles, consent | passwords are Argon2id hashes; refresh tokens are rotated and revocable |
| Catalog | products, variants, categories, media, attributes | published products have valid sellable variants |
| Pricing | price lists, promotions, tax rules | price is snapshotted on checkout; promotion rules are deterministic |
| Inventory | stock ledger, reservations, warehouses | available stock cannot be oversold; reservations expire |
| Cart & Wishlist | carts, cart lines, wishlists | quantities and product references are validated |
| Orders | order aggregate, immutable line snapshots, order timeline | legal state transitions only; order total is immutable after placement |
| Payments | provider references, payment attempts, refunds | idempotent provider requests; no PAN/CVV storage |
| Fraud | order-risk assessments, review decisions, audit notes | explainable assessments; unresolved reviews never authorize payment |
| Fulfilment | shipments, tracking, labels | operator updates follow `READY -> DISPATCHED -> IN_TRANSIT -> DELIVERED` (dispatch may go directly to delivered); payment and cancellation are event-driven |
| Search | denormalized searchable catalogue | index is rebuildable from catalogue events |
| Notifications | templates, delivery attempts, preferences | delivery is idempotent and auditable |
| Invoicing | invoice drafts, issued PDFs, immutable invoice lines | invoice creation and issue events are idempotent; fiscal/tax compliance remains an adapter policy |

Reviews are initially a Catalog submodule, with moderation and verified-purchase
checks. Split them later only if social-content volume or moderation operations
warrant it.

## Logical architecture

```mermaid
flowchart LR
  U[Browser / mobile web] --> CDN[CDN + WAF]
  CDN --> NX[Next.js storefront\nSSR / SSG / ISR]
  NX --> GW[Public API / BFF]
  GW --> CT[Checkout service]
  GW --> CA[Catalog service]
  GW --> OR[Orders service]
  GW --> PY[Payments service]
  CT --> K[Kafka]
  K --> FR[Fraud service]
  FR --> K
  CA --> PG[(PostgreSQL)]
  OR --> PG
  CT --> PG
  PY --> PSP[PCI-compliant payment provider]
  K --> OP[Order-processing service]
  K --> IN[Inventory service]
  K --> FL[Fulfilment service]
  K --> SI[Search indexer]
  K --> NO[Notification worker]
  K --> AN[Analytics service]
  SI --> SE[(PostgreSQL search projection)]
  FL --> SHIP[Shipping provider]
```

The Go application follows hexagonal architecture: HTTP/gRPC/Kafka consumers
are inbound adapters; use cases coordinate domain aggregates; repositories,
providers, Kafka, email, and search are outbound adapters. Dependencies point
inward. Use a module-per-bounded-context layout rather than a generic
`controllers/services/repositories` structure.

## Modular monolith versus microservices

| Criterion | Modular monolith | Event-driven microservices (selected) |
|---|---|---|
| Order/payment consistency | one local transaction where appropriate | requires sagas and compensation |
| Deployments | one artifact, simpler rollback | independent releases, more coordination |
| Operations | modest observability burden | Kafka, contracts, networking, tracing, platform maturity required |
| Scaling | whole application scales together | hot paths can scale independently |
| Team fit | effective for a small-to-medium product team | useful with independent domain teams |

The platform is deliberately starting with independently deployable services.
Catalog, Inventory, Orders, Payments, Fraud, Cart, Identity, Notifications,
Search, and Fulfilment own their data and integration events. This adds operational
cost, so the first implementation enforces asynchronous contracts, distributed
tracing, service-owned migrations, and local orchestration from the outset.

## Frontend and API design

Use **Next.js App Router + TypeScript** as a storefront/BFF boundary.

- SSG/ISR: category pages, editorial pages, stable product details.
- SSR: personalized account, cart, checkout, availability/price-sensitive pages.
- Client components only for interactive widgets; keep product content rendered
  on the server for SEO and fast initial load.
- Bound catalogue and recommendation upstream reads to 3 seconds; degrade to
  clearly labeled, non-purchasable samples or omit optional recommendations.
- Route-local translation dictionaries; locale-aware metadata, canonical URLs,
  `hreflang`, structured product data, XML sitemaps, and image optimization.
- Default locale: `sq`; stable translation keys, ICU-style messages, and a
  locale/currency model separate from stored business data.

The public REST API is versioned (`/v1`), resource-oriented, and documented in
OpenAPI. Use gRPC only for internal calls after a service is extracted and only
when typed, low-latency RPC offers a demonstrated benefit. The initial BFF may
call the Go application in-process or through an internal HTTP interface; it is
not a separate business-logic authority.

## API gateway / edge responsibilities

At the edge, use a managed load balancer/API gateway plus CDN/WAF. It terminates
TLS, enforces request-size limits, CORS allowlists, rate limits, bot/WAF rules,
correlation IDs, auth token validation where practical, and routing. It must
not own checkout rules, authorization decisions that require domain context, or
data aggregation that belongs in the BFF/use case.

Public write operations require an `Idempotency-Key`, scoped to authenticated
principal, endpoint, and request hash. Replay returns the stored result. Apply
tighter limits to login, password reset, checkout, and promotion endpoints.

## Data architecture

Start with one PostgreSQL cluster but a separate database and credentials per
service. This preserves transactional autonomy without requiring separate
database servers for every service. Services must never query another service's
tables; integrations are APIs or versioned events.

- PostgreSQL: source of truth for transactional modules; use migrations,
  constraints, foreign keys inside module boundaries, and `NUMERIC`/integer
  minor units for money (never floats).
- Redis: cache, rate-limit counters, short-lived sessions if needed, and
  distributed locks only when a database invariant cannot safely enforce the
  rule. It is never the source of truth for orders or stock.
- PostgreSQL Search: full-text and trigram indexes support product discovery;
  all search documents are projections that can be rebuilt from catalogue events.
- Object storage: product assets and generated documents; serve through CDN.

Inventory writes use a stock ledger and conditional updates/row locks in a
short transaction. A reservation stores product variant, warehouse, quantity,
expiry, cart/order reference, and lifecycle. Checkout creates an order and
reservation atomically where co-located; payment confirmation finalizes it
through idempotent state transitions. PostgreSQL `READ COMMITTED` is adequate
for most flows when guarded by constraints and conditional updates; use row
locking selectively. Avoid long transactions and serializable isolation by
default.

Compose bounds PostgreSQL pools with `DB_POOL_MAX_CONNS` (default 10) and
`DB_POOL_MIN_CONNS` (default 0); every service exposes pool occupancy and
connection-wait totals on its authenticated metrics endpoint. Set the maximum
from the database connection budget divided across replicas, with reserved
capacity for migrations and operations. Use query plans and indexes based on
observed access paths. Add read replicas for read-heavy catalogue workloads only after
connection and query tuning. Partition time-growing audit/outbox/event tables
when retention data proves it helpful. Shard only when a single primary cannot
meet measured write/storage limits after vertical scaling and partitioning;
sharding complicates transactions, rebalancing, and support.

## Synchronous and asynchronous interactions

| Interaction | Pattern | Reason |
|---|---|---|
| Browse product/search | synchronous read + cache/index | immediate UX |
| Add cart / place order | synchronous command | caller needs a definitive response |
| Payment provider | synchronous request + webhook reconciliation | provider is external and may be delayed |
| Catalogue to search | Kafka event | index is an independent, rebuildable projection |
| Order risk check | Kafka event + decision gate | order payment waits for a fraud allow and inventory reservation |
| Order confirmation / emails | Kafka event | delivery must not delay checkout |
| Fulfilment / shipping updates | Kafka + provider adapters | asynchronous external workflow |
| Analytics | Kafka event | paid-order popularity is an aggregate projection and never gates checkout |

No synchronous call chain should make checkout depend on search, notification,
or analytics availability. Set explicit deadlines, bounded retries with jitter,
circuit breakers for dependencies, and bulkheads for providers.

## Kafka and reliable event delivery

Domain events are facts, named in the past tense, such as
`commerce.order.v1.OrderPlaced`, `commerce.inventory.v1.ReservationConfirmed`,
and `commerce.payment.v1.PaymentCaptured`. Use a registry-backed JSON Schema or
Protobuf contract with compatibility checks; Protobuf is preferred for internal
Kafka events, while JSON/OpenAPI remains preferred at the public edge.

```mermaid
sequenceDiagram
  participant C as Customer
  participant O as Order use case
  participant DB as PostgreSQL
  participant R as Outbox relay
  participant K as Kafka
  participant I as Inventory
  participant F as Fraud
  participant P as Payment worker
  C->>O: Place order (idempotency key)
  O->>DB: order + outbox event (one transaction)
  O-->>C: 202/order pending payment
  R->>DB: claim unpublished outbox records
  R->>K: OrderPlaced (key = order ID)
  K->>I: consume OrderPlaced
  K->>F: consume OrderPlaced
  I->>K: ReservationMade
  F->>F: persist explainable risk assessment + outbox
  F->>K: AssessmentCompleted
  K->>O: inventory and fraud decisions
  O->>O: wait for fraud allow and inventory reservation
  O->>K: PaymentRequested
  K->>P: consume PaymentRequested
  P->>P: persist pending payment; create hosted session on customer request
  P->>DB: payment attempt + outbox PaymentAuthorized/Failed
```

The outbox relay is at-least-once: mark publication only after broker
acknowledgment and make consumers idempotent. Consumers persist a processed
event ID (or use an inbox) with their state update. Kafka's key is the aggregate
ID, guaranteeing partition order for that aggregate, not a global order. Use
consumer groups for horizontal work distribution. Retry transient failures with
bounded delayed retries; send exhausted or non-retryable messages to a DLQ
containing the original payload, error, attempts, and correlation ID. DLQ
replay is controlled, observable, and idempotent.

Kafka exactly-once features do not make database + external payment effects
exactly once. The practical guarantee is at-least-once transport plus
idempotent handlers, provider idempotency keys, immutable audit records, and
reconciliation jobs. Rebuild projections by replaying retained events or by a
catalogue snapshot export. Use a saga for long-running order progression;
compensate by releasing reservations/cancelling authorization, never by deleting
financial history.

## Availability, resilience, and disaster recovery

Deploy stateless application pods across at least three availability zones,
with horizontal pod autoscaling, rolling deploys, PodDisruptionBudgets, resource
requests/limits, liveness probes for deadlocks, and readiness probes that fail
when the instance cannot safely serve traffic. Do not make readiness depend on
noncritical downstream dependencies such as search.

Production state stores need multi-AZ replication, automated backups, point in
time recovery, encrypted snapshots, and regularly tested restores. Define RPO
and RTO with the business before choosing replication/DR cost; a reasonable
initial target is RPO <= 5 minutes and RTO <= 4 hours, then test it quarterly.
Use CDN caching with explicit invalidation/versioned media. Multi-region
active-active writes are not an initial requirement; a warm standby region is
safer and cheaper.

## Security baseline

- OIDC/OAuth 2.1-style authorization-code flow with PKCE for browser login;
  use a proven identity provider rather than implementing an authorization
  server. Short-lived access tokens, rotated refresh tokens, device/session
  revocation, and secure `HttpOnly`, `Secure`, `SameSite` cookies.
- Argon2id passwords with unique salts and tuned memory/time parameters;
  MFA ready for administrators.
- Server-enforced RBAC plus resource-level authorization; separate customer,
  support, catalogue editor, fulfilment, and administrator permissions.
- TLS in transit, KMS-managed encryption at rest, secret manager with rotation,
  least-privilege workload identities, and no secrets in source/control-plane
  logs.
- Strict input schemas, parameterized SQL, output encoding, CSP, CSRF defenses
  for cookie-authenticated writes, narrow CORS, dependency/image scanning, and
  immutable audit entries for privileged/financial actions.
- Redirect or tokenize card entry through the PCI provider's hosted fields or
  hosted checkout. Validate signed payment webhooks and reconcile provider
  reports with internal payment records.

Threat-model checkout, account recovery, admin functions, webhooks, and supply
chain before launch. Log security events without tokens, passwords, address
details beyond need, or payment data.

## Observability

Adopt OpenTelemetry at ingress and propagate W3C trace context plus a correlation
ID through HTTP, gRPC, Kafka headers, jobs, and provider calls. Export metrics
to Prometheus and traces/logs to a centralized backend. Use structured JSON logs
with redaction.

Minimum golden signals: request rate/errors/latency, saturation, database pool
and query latency, Kafka consumer lag/DLQ volume, outbox age, inventory
reservation expiry/failure, payment authorization failures, order-state delay,
cache hit rate, and webhook verification failures. Alert on customer impact,
not merely pod restarts. Every service/module exposes `/livez`, `/readyz`, and
authenticated metrics as it is separated.

The local Compose stack exposes authenticated request counters, latency
histograms, and PostgreSQL pool utilization/wait totals at HTTP services and
scrapes them into Prometheus. Alerts cover service/exporter availability, HTTP
error rate and p95 latency, sustained database-pool pressure, Kafka consumer lag,
outbox age, and dead-letter publication. This is an initial diagnostic slice; database
query latency, Kafka lag/DLQ, outbox age, frontend Web Vitals, and distributed
trace export are still required before production operations. Run a bounded
local catalog baseline with
`go run ./tests/performance -requests 200 -concurrency 20`; use representative
staging data and traffic before setting production SLOs or considering shards.

## Delivery, infrastructure, and testing

Use a monorepo initially: Go backend, Next.js storefront, versioned API/event
contracts, deployment manifests, Terraform, and documentation. CI runs
format/lint, unit tests, dependency/SAST/secret scans, contract compatibility,
integration tests against ephemeral PostgreSQL/Redis/Kafka, container builds,
SBOM generation, and image scanning. CD promotes immutable artifacts through
staging to production using migrations designed for expand/contract compatibility.

Terraform owns cloud resources; Kubernetes manifests/Helm or Kustomize own app
deployment. Start with managed PostgreSQL/Kafka/object storage and a managed
Kubernetes offering only if its operational overhead is justified. For an early
team, a managed container platform is a valid simpler alternative; portability
is less valuable than reliable operations.

Testing layers: domain unit tests; repository and adapter integration tests;
OpenAPI/Kafka contract tests; checkout and payment-webhook end-to-end tests;
load tests for browse/checkout; dependency/security scanning; restore and DLQ
replay drills. Introduce chaos testing only after normal failure handling is
covered and observable.

## Phased implementation roadmap

1. **Foundation and decisions** — approve this ADR; choose cloud/managed
   providers, payment/identity/shipping providers, SLOs, RPO/RTO, data
   classification, and initial product catalogue scope. Create threat model and
   API/event naming standards.
2. **Platform skeleton** — monorepo, Go modular architecture, Next.js i18n
   shell, local Docker developer environment, CI, Terraform baseline, secrets,
   observability primitives, PostgreSQL/Redis, and migrations.
3. **Public catalogue** — catalogue, categories, media, Albanian SEO storefront,
   search projection, cache rules, admin catalogue workflow, and accessibility
   baseline.
4. **Identity and cart** — OIDC integration, customer account/profile, RBAC,
   cart/wishlist, rate limits, audit logging, and security tests.
5. **Checkout core** — pricing snapshot, inventory ledger/reservations, orders,
   idempotent commands, transactional outbox, Kafka, and saga state model.
6. **Payments and fulfilment** — PCI provider integration, signed webhooks,
   reconciliation, shipment/tracking integrations, notifications, refunds and
   support operations.
7. **Hardening and launch** — full SLO dashboards/alerts, performance and
   penetration testing, backup restore/DR exercise, privacy/retention review,
   operational runbooks, and controlled release.
8. **Evidence-based extraction** — separate Search/Notifications/other modules
   only when scale, reliability isolation, or team ownership crosses the stated
   thresholds.

## Decisions required before Phase 2

1. Target cloud/region and data-residency requirements.
2. Payment provider(s) available to the Albanian business entity and settlement
   currencies; confirm hosted-fields/hosted-checkout support.
3. Identity provider selection and customer/admin MFA policy.
4. Initial catalogue size, order-volume forecast, warehouse model, shipping
   carriers, VAT/invoicing obligations, and launch countries/currencies.
5. Availability/SLO and disaster-recovery budget.

