# ShopClass Software Architecture Learning Guide

This guide teaches the engineering behind ShopClass from first principles.

It is based on `ECOMMERCE_ARCHITECTURE_OVERVIEW.md` and the actual implementation. Read each chapter in order. Do not treat `ARCHITECTURE.md` as proof of what exists; verify an engineering claim by finding its database table, route, Kafka consumer, outbox write, or deployment setting.

---

## Chapter 1: How to Read a Distributed System

### General concept

A distributed system is a set of programs that communicate through networks and each maintain some state. The difficult part is not writing the individual functions. It is answering:

- What service owns this state?
- Which operation is synchronous?
- Which operation is eventual?
- Who is allowed to change the state?
- What happens if a service crashes between steps?
- How do we recognize retries?
- How can we prove what happened?

Before adding code, build a mental model of three things:

1. **Actors**: browser, gateway, services, Kafka, databases, providers.
2. **Commands**: requests that ask the system to change state.
3. **Facts**: events that say a change already happened.

### How ShopClass applies it

The repository is a monorepo of independently deployable Go binaries. Its public edge is Next.js plus the Gateway:

- `web/app/` is the customer-facing UI.
- `web/app/api/` is a server-side proxy/BFF.
- `services/gateway/cmd/gateway/main.go` routes public `/v1/*` requests.
- `services/<domain>/cmd/<domain>/main.go` owns a domain's HTTP and Kafka adapters.
- `contracts/` defines shared event contracts.
- `platform/` contains infrastructure used by every service.

There is no single ShopClass database. One PostgreSQL database container is configured per domain in `docker-compose.yml`, for example `catalog-db`, `orders-db`, `inventory-db`, and `payments-db`.

### Practical example

“Place an order” is not a single service call. It begins in Next.js, passes through the gateway and Checkout, then spans Kafka, Orders, Inventory, Fraud, and later Payments, Fulfilment, Invoicing, and Notifications.

The source of truth for the order is Orders PostgreSQL. Catalog does not make itself the order authority. Payment authority does not become order authority. This separation keeps a provider fact from silently becoming a completed order.

### Trade-offs

**Advantages**

- Independently understandable domain state.
- Independent scaling and deployment.
- Failures can be isolated.
- Domain-specific databases and schemas.

**Costs**

- No cross-database transaction.
- More networking and operational failure modes.
- Eventual consistency.
- Contract, tracing, and replay work become mandatory.

**Alternative**

A modular monolith would place checkout, catalog, stock, and orders in one process and one database. That is simpler for a small team, but makes independent deployment and scaling less natural.

### Your first exercise

Draw this simple chain from memory:

```text
Browser -> Next.js -> Gateway -> Identity/Catalog/Pricing/Checkout
                         |
                       Kafka
                         |
           Orders/Inventory/Fraud/Payments/...
```

Then open `docker-compose.yml` and verify every database and service port.

---

## Chapter 2: Boundaries and Ownership

### General concept

Every bounded context owns:

- a domain vocabulary,
- write invariants,
- a database,
- APIs or events,
- a reason to exist.

Ownership means more than “which folder is responsible.” It means which service can make the authoritative state transition.

A good test is:

> If two services disagree, which service is allowed to decide?

For example, the payment provider can say “captured.” Payments can say “captured in our records.” Orders decides whether the order becomes `PAID`.

### How ShopClass applies it

| Domain | Authority |
|---|---|
| Identity | Account, password, session, role |
| Catalog | Listing and published product state |
| Pricing | Quote and service-owned price projection |
| Checkout | Checkout command and customer snapshots |
| Orders | Order aggregate and paid/failed/cancelled state |
| Inventory | Available stock and reservation lifecycle |
| Payments | Provider payment/refund record |
| Fraud | Risk assessment and review decision |
| Fulfilment | Shipment and return state |
| Invoicing | Invoice and PDF state |
| Seller | Seller membership/status |

The authority is visible in SQL. For example:

- Orders changes `orders.status` in `services/orders/cmd/orders/main.go`.
- Inventory updates `stock.available_quantity` and `reservations.status` in `services/inventory/cmd/inventory/main.go`.
- Payments updates `payments.status` and writes `PaymentCaptured` in `services/payments/cmd/payments/main.go`.
- Fulfilment changes shipment state in `services/fulfilment/cmd/fulfilment/main.go`.

No service should write another service's database. This is reinforced by separate connection URLs in `docker-compose.yml`.

### Practical example

Catalog owns the product name and listing status. Pricing consumes `ProductPublished` and stores a denormalized price. Pricing should not update the product description in Catalog. Search consumes the same publication fact and maintains `search_products`.

Those services have copies, but Catalog remains the authority.

### Trade-offs

**Centralized authority**

- Fewer conflicting implementations.
- Easier direct consistency.
- Creates a bottleneck or coupling.

**Distributed authority**

- Independent release and scaling.
- Eventual consistency.
- Requires replay, contracts, and reconciliation.

ShopClass chooses distributed authority for larger commerce workflows, but keeps one authority per domain.

### Mental model

Use:

```text
Owner + write model + APIs/events + invariants
```

For a new feature, first place it under this structure. Do not start with “which endpoint should call it.”

---

## Chapter 3: Inside a Service

### General concept

Even in a microservice architecture, each process should remain internally organized.

A typical execution has:

1. Configuration and dependencies.
2. Migration.
3. HTTP route setup.
4. Kafka consumer startup.
5. Outbox relay startup.
6. HTTP server startup.

Inbound adapters receive a request or event. The domain logic validates it and changes local state. Outbound adapters persist state or publish facts.

### How ShopClass applies it

Most services use `main.go` as a small composition root and place all route handlers and state logic in the same file. There is no framework-level repository layer. The pattern is:

```text
Environment -> PostgreSQL pool -> HTTP mux -> Kafka consumer -> Outbox relay -> Server
```

Examples:

- `services/catalog/cmd/catalog/main.go`
- `services/orders/cmd/orders/main.go`
- `services/payments/cmd/payments/main.go`
- `services/identity/cmd/identity/main.go`

Shared infrastructure is imported from:

- `platform/dbx`
- `platform/httpx`
- `platform/eventbus`
- `platform/idempotency`
- `platform/observability`

### Practical example: Orders startup

Open `services/orders/cmd/orders/main.go`.

It:

1. creates a signal-aware context,
2. opens the Orders PostgreSQL pool,
3. applies migrations,
4. starts the outbox relay,
5. starts four Kafka consumers,
6. registers HTTP routes,
7. runs the HTTP server.

The relevant consumer functions include:

- `consumeReservations`
- `consumeFraudAssessments`
- `consumePayments`
- `consumeCheckout`

That demonstrates service composition: one process owns both inbound HTTP behavior and inbound event behavior.

### Practical example: Payments startup

`services/payments/cmd/payments/main.go` has:

- the capture webhook route,
- the Raiffeisen session route,
- the reconciliation route,
- `PaymentRequested` consumer,
- order cancellation/failure consumer,
- outbox relay,
- maintenance/cleanup worker.

It is intentionally provider-heavy. Provider details are isolated from Orders so Orders does not know about bank-specific sessions or webhook fields.

### Trade-offs

**One file per service**

- Easier to understand vertically.
- Fast for a vertical slice.
- Less separation for a large domain.

**Formal packages/layers**

- Stronger test boundaries.
- More boilerplate.
- Better team scaling.

The current repository is in a useful middle ground: domain functions are in executable code, while shared infrastructure is extracted.

---

## Chapter 4: The Public Request Path

### General concept

A request should pass a thin edge, perform an authenticated domain command, and return a definitive result when the command can be answered synchronously.

A public edge should generally handle:

- routing,
- TLS termination,
- session resolution,
- rate limits,
- correlation,
- request-size/header limits,
- not domain state.

### How ShopClass implements it

```mermaid
sequenceDiagram
  participant Browser
  participant Next as Next.js
  participant GW as Gateway
  participant ID as Identity
  participant Service as Domain service
  Browser->>Next: action
  Next->>GW: HTTP + cookie + Idempotency-Key
  GW->>ID: introspect session
  ID-->>GW: customerId + role
  GW->>Service: route + trusted identity headers
  Service->>Service: validate + local transaction
  Service-->>GW: result
  GW-->>Next: result
  Next-->>Browser: UI result
```

The gateway route table is in `services/gateway/cmd/gateway/main.go`.

The gateway removes:

- `X-Customer-ID`
- `X-Principal-Role`

before resolving or setting identity. It calls Identity at `/v1/auth/introspect` for non-auth routes that contain a session cookie.

Guest checkout is a controlled exception. For a UUID Idempotency-Key and selected routes, it derives a stable guest identity using HMAC and `AUTH_GATEWAY_SECRET`.

The derived guest identity lets a guest create quotes, checkout, track orders, and create hosted payment sessions without a cookie session. This is implemented in `guestCheckoutCustomerID` in the gateway.

### Practical example

A logged-in customer requests its address:

1. Browser sends the session cookie.
2. Next.js API route forwards the cookie.
3. Gateway sees `/v1/auth/addresses`.
4. Gateway introspects with Identity.
5. Identity verifies the session hash and role.
6. Gateway sets `X-Customer-ID`.
7. Identity or another service uses that trusted header.

The downstream service does not read the opaque session cookie directly.

### Trade-offs

**Gateway session resolution**

- Centralizes public identity.
- Adds an HTTP hop.
- Identity becoming unavailable can block non-auth requests.

**Downstream token validation**

- Fewer service calls.
- Duplication and key-distribution complexity.
- Stateless services.

The current implementation chooses gateway introspection.

---

## Chapter 5: HTTP, gRPC, and Kafka

### General concept

Use synchronous communication when the caller needs an immediate answer. Use asynchronous communication when the caller has made a business decision and downstream work should happen independently.

There are three patterns:

| Pattern | Example |
|---|---|
| HTTP | Browser request or immediate catalog/quote lookup |
| gRPC | Typed internal RPC after demonstrated low-latency need |
| Kafka | Durable fact emitted after state change |

### How ShopClass implements synchronous communication

- Next.js to Gateway: HTTP.
- Gateway to services: HTTP reverse proxy.
- Gateway to Identity: HTTP session introspection.
- Catalog to Sellers: HTTP internal seller approval check.
- Checkout to Pricing: gRPC, with HTTP fallback.
- Payments to RaiAccept: HTTPS provider integration.
- Identity to OAuth providers: HTTPS/OIDC/OAuth.

The gRPC bridge for Pricing is in `platform/pricingrpc/pricingrpc.go`. Compose sets:

- `PRICING_URL=http://pricing:8089`
- `PRICING_GRPC_URL=pricing:9089`

The Checkout service chooses gRPC first and falls back to HTTP if it is unavailable.

### How ShopClass implements asynchronous communication

Kafka carries facts in versioned JSON events. The producer writes an outbox record and a consumer processes it after a relay publishes it.

Kafka is used for:

- Catalog publication,
- checkout/order creation,
- inventory/fraud decisions,
- payment capture,
- fulfilment,
- invoice and email,
- analytics,
- commissions and settlements.

Kafka is not used to make the state-changing database write in the producer atomic with broker delivery. The transactional outbox provides that practical guarantee.

### Practical example

Catalog approves a listing:

1. Catalog updates `products.published=true`.
2. Catalog inserts `ProductPublished` into its outbox in the same transaction.
3. The commit succeeds.
4. The outbox relay publishes to `commerce.catalog.v1`.
5. Search and Pricing consume the event.

If Kafka is unavailable, the database commit still succeeds and the outbox record remains pending.

### Trade-offs

**HTTP**

- Strong request/response semantics.
- Immediate caller dependency.
- Cascading failures.

**gRPC**

- Typed internal contract.
- Lower overhead.
- Operational and tooling complexity.

**Kafka**

- Buffer and independent consumers.
- Replay and decoupling.
- Eventual consistency and operational burden.

---

## Chapter 6: Kafka in This Repository

### General concept

Kafka provides:

- ordered partitioned logs,
- persistent messages,
- consumer groups,
- at-least-once redelivery,
- independent replayable projections.

It does not automatically give exactly-once business correctness. Business handlers must account for duplicates.

### The event envelope

Every event is encoded with `contracts.Event[T]` in `contracts/events.go`.

Important fields:

- `id`: immutable event identity,
- `type`: versioned event name,
- `version`: must be `1`,
- `occurredAt`,
- `producer`,
- `aggregateType` / `aggregateId`,
- `correlationId`,
- `causationId`,
- `key`: Kafka partition key,
- `data`: event payload.

`NewEvent` constructs a complete event. It sets both `aggregateId` and `key` to the aggregate ID.

The Kafka key ensures all events for the same order/product/seller stay ordered on one partition.

### The topic table

Defined in `contracts/TOPICS.md`:

| Topic | Producer | Main consumers |
|---|---|---|
| `commerce.catalog.v1` | Catalog | Pricing, Search |
| `commerce.inventory.v1` | Inventory | Orders, Fulfilment-adjacent projections |
| `commerce.orders.v1` | Orders | Payments, Inventory, Fraud, Fulfilment, Invoicing |
| `commerce.checkout.v1` | Checkout | Orders |
| `commerce.payments.v1` | Payments | Orders, Inventory |
| `commerce.fraud.v1` | Fraud | Orders |
| `commerce.notifications.v1` | Identity, Inventory, Invoicing | Notifications |
| `commerce.commissions.v1` | Commissions | Settlements |
| `commerce.fulfilment.v1` | Fulfilment | Notifications, Analytics |

Every topic in Compose is initialized in `docker-compose.yml` with one partition and one replica.

### Producer side

The model change and outbox row are written in one transaction.

Catalog example:

```text
UPDATE products
INSERT INTO outbox(...)
COMMIT
```

The relay is `platform/eventbus/outbox.go`.

It:

1. starts a transaction,
2. selects the oldest unpublished event for each topic/key,
3. locks only rows it can publish,
4. publishes with `RequireAll`,
5. updates `published_at`,
6. commits the transaction.

If the broker write succeeds but the database mark-commits fails, Kafka may deliver the same event twice. That is why every consumer must deduplicate.

### Consumer side

The implementation is `platform/eventbus/consumer.go`.

`Consume`:

- creates a Kafka reader,
- uses a consumer group,
- retries each handler five times,
- writes exhausted messages to `<topic>.dlq`,
- commits the source offset only after handler success or DLQ success.

Consumer reconnect has bounded exponential backoff.

A handler must:

1. decode the event,
2. ignore unrelated event types,
3. begin a PostgreSQL transaction,
4. insert `event.ID` into `processed_events`,
5. make its state change,
6. commit.

The inbox insert and state change are in the same transaction. A duplicate event gets no second effect.

### Kafka key and ordering

Kafka's key is the aggregate ID. The broker partitions records with that key consistently.

The outbox relay also prevents newer events for the same topic/key from passing an older unpublished event. This is implemented in `PublishOutboxBatch`.

It guarantees no wider global order, only aggregate ordering in the same topic.

### Practical example

An order can receive:

- `InventoryReservationMade`
- `FraudAssessmentCompleted`
- `PaymentCaptured`
- `ReservationConfirmed`

Their Kafka partition may preserve the order generated by their producer topics, but the consumer cannot assume a cross-topic global order. Orders reconciles state rather than assuming all facts arrive in a predetermined sequence.

### Trade-offs

**At least once**

- Safe under crashes.
- Duplicate handlers possible.
- Requires inbox/idempotency.

**Exactly once**

- Kafka transaction support can reduce transport duplicates.
- Database/provider side effects remain non-transactional.
- Operational complexity.

ShopClass uses at-least-once and local inbox transaction semantics.

---

## Chapter 7: Transactional Outbox and Inbox

### General concept

The core problem is:

> A database change succeeds, but Kafka delivery fails.

Or:

> Kafka delivery succeeds, but the database consumer fails.

You cannot atomically commit PostgreSQL and Kafka with a normal HTTP/message transaction. The outbox/inbox pattern solves this as two local transactions plus retries.

### Outbox

For a producer:

```text
BEGIN
  change state
  insert event into outbox
COMMIT
```

Later:

```text
publish outbox row
mark published
```

The retry is safe because outbox delivery is at least once.

### Inbox

For a consumer:

```text
BEGIN
  insert event ID into processed_events
  apply state change
COMMIT
```

If the event has already been processed, skip it.

### How ShopClass applies it

Most service databases contain:

- `outbox`,
- `processed_events`,
- a domain table,
- indexes for unpublished/outbox ordering.

Examples:

- Catalog migration: `services/catalog/cmd/catalog/migrations/001_initial.sql`
- Orders migration: `services/orders/cmd/orders/migrations/001_initial.sql`
- Inventory migration: `services/inventory/cmd/inventory/migrations/001_initial.sql`
- Payments migration: `services/payments/cmd/payments/migrations/001_initial.sql`

The outbox common implementation is `platform/eventbus/outbox.go`.

The DLQ implementation is `platform/eventbus/consumer.go`.

### Practical example

Inventory processes `PaymentCaptured`:

1. opens a local transaction,
2. acquires an advisory lock for the order,
3. inserts the event ID in `processed_events`,
4. updates reservations from `ACTIVE` to `CONFIRMED` or emits failure,
5. writes new outbox events,
6. commits.

If Kafka redelivers the event, the event ID is already processed and the state update is skipped.

### Alternative trade-offs

**Outbox table**

- Preserves ordering.
- Simple operational model.
- Accumulates pending records if broker is unavailable.

**Kafka Connect CDC**

- Less application code.
- Coupled to database internals.
- Requires stronger database/connector operations.

**Transactional producer API**

- Atomic Kafka writes around producer state.
- Cannot include a separate PostgreSQL transaction.
- Still leaves external/payment side effects.

---

## Chapter 8: Distributed Transactions and Sagas

### General concept

A distributed transaction spans several independent databases. A two-phase commit can provide an atomic protocol, but it creates:

- distributed lock risk,
- operational coupling,
- availability loss,
- complexity for external providers.

A saga is usually more practical. It represents a long-running business workflow as state transitions and events.

A saga is either:

- coordinated by a central service, or
- choreographed by independent event consumers.

ShopClass uses a **mostly central Orders authority** with event-fed Inventory and Fraud participation.

### How ShopClass implements it

Checkout state starts in `checkout`.

Orders owns the order state machine:

- `PENDING_INVENTORY`
- `PENDING_FRAUD_REVIEW`
- `PENDING_PAYMENT`
- `PENDING_FINANCE_APPROVAL`
- `PAID`
- `FAILED`
- `CANCELLED`
- `REFUND_REQUESTED`
- `REFUNDED`

Inventory and Fraud send facts:

- `ReservationMade`
- `ReservationFailed`
- `ReservationExpired`
- `ReservationConfirmed`
- `AssessmentCompleted`

Orders reconciles facts instead of performing a single distributed transaction.

### Important transitions

**Fraud allow + reservation made**

Orders activates payment.

**Inventory and fraud gates pass**

Orders emits `PaymentRequested`.

**Capture arrives**

Orders stores capture details.

**Reservation confirms**

Orders verifies a capture exists and marks the order `PAID`, then emits `OrderPaid`.

**Failure arrives after capture**

Orders marks `REFUND_REQUESTED` and emits `OrderPaymentCompensationRequired`.

**Fraud denies**

Orders marks `FAILED` and emits `OrderFailed`.

### Practical example

Imagine this sequence:

1. Inventory reserves stock.
2. Fraud assessment is slow.
3. Payment is not requested.
4. Fraud later returns `ALLOW`.
5. Orders finds `inventory_reserved=true`.
6. Orders activates payment.

The reverse order also works:

1. Fraud allows.
2. Inventory reservation remains incomplete.
3. Fraud is stored as allow.
4. Inventory later reserves.
5. Orders activates payment.

This reconciliation is why state flags exist in `orders`:

- `inventory_reserved`
- `reservation_confirmed`
- `fraud_decision`
- `captured_payment_id`
- `captured_provider_reference`

### Invariants

The current implementation is not based on a distributed transaction, but it has these practical invariants:

- Stock can only be reserved once for an order.
- Inventory confirmation requires an active hold.
- Payment can only change to paid after capture and confirmation.
- `OrderPaid` is the downstream authorization for fulfilment/invoicing.
- Cancel/fail states prevent or release work.

### Compensation

If capture arrives after an order is no longer payable, Orders enters `REFUND_REQUESTED`. Payments exposes reconciliation but does not automatically refund all capture states.

Compensation is state and audit work, not deletion.

### Trade-offs

**Saga**

- Good availability.
- Eventual consistency.
- Hard to visualize and replay.

**Choreography**

- Loose coupling.
- Hard global debugging.
- Hidden dependencies.

**Orchestration**

- Central state machine.
- Clear authority.
- Central service can become complex.

ShopClass uses a hybrid: Orders is authoritative for order progression, while Kafka carries workflow facts.

---

## Chapter 9: Idempotency and Retries

### General concept

Every network has uncertain delivery:

- Did the request reach the server?
- Did the server execute it?
- Did the response get lost?
- Did Kafka deliver twice?
- Did the provider retry a webhook?

A duplicate must be distinguishable from a second intentional operation.

Idempotency is usually scoped to:

- principal,
- operation,
- idempotency key,
- request hash.

### How ShopClass implements it

The database helper is `platform/idempotency/store.go`.

`ReplayOrReserve`:

1. inserts an idempotency row,
2. checks whether the key was used,
3. compares the request hash,
4. returns replay/mismatch/pending/result.

Checkout and Orders have `idempotency_records` in their database migrations.

The web checkout flow generates a browser UUID from a cart revision and payload fingerprint:

```text
cartRevision + JSON payload
-> SHA-256 fingerprint
-> stable Idempotency-Key
```

It is implemented in `web/app/cart-provider.tsx` and `web/app/checkout/checkout-form.tsx`.

The gateway also derives guest identity from this key.

### Payment retries

Payments uses:

- provider notification keys,
- provider state checks,
- provider reference uniqueness,
- duplicate capture detection,
- conflicting capture reference rejection.

The capture decision is implemented in `services/payments/cmd/payments/main.go`.

### Kafka retries

Every Kafka handler receives the same event ID if Kafka redelivers. The `processed_events` table makes the state effect one-time.

Outbox retries repeat the same event payload/ID. At least-one delivery is expected.

### Practical example

The browser retries Checkout with the same key but the same body:

- Checkout finds an existing idempotency record.
- The hash matches.
- It returns the original stored response.
- No second checkout/outbox row is created.

The browser retries with a different body under the same key:

- The hash differs.
- Checkout returns `409`.

The browser retries while the first request is still in progress:

- Checkout detects status `0`.
- It returns `409`.

### Alternatives

**Client UUID**

- Low server complexity.
- Caller must preserve it.
- Suitable for checkout/order commands.

**Provider idempotency key**

- Necessary for external bank calls.
- Provider-specific.
- Must handle conflict/unknown state.

**Natural key**

- `order_id`, `event_id`, `provider_notification_key`.
- Strong because the identity already exists.
- Not every operation has one.

---

## Chapter 10: Failure Handling

### General concept

Classify failures before designing recovery:

| Failure | Behavior |
|---|---|
| Validation | reject immediately |
| Transient network | retry |
| Ambiguous external operation | reconcile |
| Permanent domain failure | compensate/fail |
| Data corruption/contract mismatch | quarantine/DLQ |

The same HTTP 500 is not appropriate for every case.

### HTTP failures

`platform/httpx/` provides:

- request context,
- correlation ID,
- traceparent handling,
- metrics,
- bounded server behavior,
- liveness/readiness,
- graceful shutdown.

HTTP services use signal-aware contexts and drain active requests.

Database readiness fails when the pool cannot ping. Process liveness remains successful during database outages, so orchestrators do not restart a process solely for dependency loss.

### Kafka failures

The implementation retries a handler five times.

After exhaustion:

1. publish original value with key preserved to `<topic>.dlq`,
2. add `x-original-topic`, `x-attempt`, `x-error`, and `x-failed-at`,
3. commit the source offset.

The replay tool is `platform/eventbus/cmd/replay/main.go`.

This prevents a permanently malformed event from blocking a partition.

### Outbox failures

The relay polls every 500 ms when healthy. Database or broker failures use bounded exponential backoff up to 30 seconds.

A backlog does not mean the operation failed; it means delivery is stalled or the broker is unavailable.

### Pricing and Checkout failures

Checkout:

- cannot find/consume quote: `422` or `409`,
- pricing unavailable: `503`,
- quote mismatch: `409`,
- database unavailable: `503`.

It uses a synchronous quote call because checkout needs a definitive price snapshot.

### Inventory failures

Inventory first locks every stock row for the order. If any line is unavailable, it does not leave earlier stock rows reserved.

It emits `InventoryReservationFailed` and commits that fact in the outbox.

### Payment failures

Payments distinguishes:

- provider capture,
- provider reference conflict,
- order closed,
- refund processing,
- refund failed,
- refund uncertain.

An uncertain provider operation is reconciled instead of silently retried.

### Fraud failure

The README states fail closed if the fraud assessment is unavailable. Orders has `PENDING_FRAUD_REVIEW` behavior and does not progress to payment until a decision exists.

### Notification failures

Notifications use an explicit delivery lease. It retries `SENDING` work and moves persistent failures to `DEAD` after five attempts.

### Alternatives

**Retry**

- Good for temporary database/network errors.
- Dangerous for provider operations without idempotency.
- Must use bounded delay.

**Circuit breaker**

- Stops repeated calls to an unhealthy dependency.
- Not implemented here.
- Useful for Pricing/Identity/provider calls.

**Bulkhead**

- Separate thread pools/connections for critical paths.
- Not implemented as a named pattern.

---

## Chapter 11: Tracing a Request Across ShopClass

### General concept

To trace a request, record an identity that survives every adapter:

- correlation ID,
- trace ID,
- causation ID,
- event ID,
- Kafka key.

Correlation asks: “Which business flow is this?”

Causation asks: “Which event caused this event?”

Aggregate key asks: “Which order/product/cart does this belong to?”

### How ShopClass implements it

`platform/httpx/correlation.go` style behavior is implemented in `httpx.Correlation`.

Gateway behavior:

- accepts W3C `traceparent`,
- generates a valid one if absent/malformed,
- propagates it downstream,
- removes downstream echo headers,
- keeps one gateway-authoritative trace/correlation pair.

Event constructors set:

- `correlationId` from the HTTP or event context,
- `causationId` to the triggering event ID,
- aggregate key to order/product/checkout ID.

### Practical trace: successful checkout

Assume correlation ID `c-123`.

1. Next.js generates/forwards it.
2. Gateway forwards it to Pricing and Checkout.
3. Pricing creates `QuoteCreated` with correlation `c-123`.
4. Checkout consumes quote and writes `CheckoutStarted` with the same correlation.
5. Orders writes `CheckoutStarted`'s causation and `OrderPlaced` with `correlationId=c-123`.
6. Inventory reservation events retain the same correlation.
7. Fraud assessment events retain the same correlation.
8. Payment capture, outbox, and refund events keep the correlation where the implementation has it.
9. Fulfilment and invoicing use the order event correlation/causation fields.

The Kafka key for those order events should be the Order ID.

### Practical debugging query pattern

1. Find the checkout ID or HTTP correlation ID in gateway structured logs.
2. Query Order rows and event outbox if the ID was converted.
3. Follow Kafka by aggregate key/order ID.
4. Check `processed_events` in each consumer database.
5. Check the outbox `published_at` and age.
6. Check DLQ topics.
7. Check payment notifications/capture state.
8. Check inventory reservation status.
9. Check fulfilment/invoice state.

This is a directed investigation. Do not start by searching every table.

### Trade-offs

**Correlation IDs**

- Simple and portable.
- Not complete distributed timing.

**Distributed traces**

- Rich spans and timing.
- Requires instrumentation/backend.
- ShopClass currently parses/propagates trace headers but does not export traces.

**Database audit**

- Durable evidence.
- Schema and data growth.
- Privacy and retention design needed.

---

## Chapter 12: Adding a New Feature Safely

### General concept

A feature should be implemented as a bounded change:

1. Identify the owner.
2. Identify the command.
3. Identify the source of truth.
4. Decide sync or async.
5. Define idempotency.
6. Define data and contract.
7. Define failure behavior.
8. Add observability.
9. Add tests.
10. Deploy and observe.

Do not begin with “add a route and call three services.”

### Example feature: gift wrapping

Suppose the product team wants customers to select gift wrapping for an order.

#### Step 1: Ownership

Gift wrapping affects the checkout snapshot and order. Orders may own whether a paid order has the option; Checkout owns the customer's requested value.

The shipment label can consume the fact later, but Fulfilment must not become the source of the customer's original request.

#### Step 2: Synchronous command

Checkout should accept a `giftWrapping` field and validate it. Pricing does not need to know if wrapping is free or fixed; if wrapping changes price, Pricing must own the quote calculation.

#### Step 3: Persistence

Add:

- a checkout column and migration,
- an order column/line snapshot only if it must survive order placement,
- an invoice/fulfilment snapshot if its original value is material.

Do not add the field to every table until you know who reads it.

#### Step 4: Idempotency

Use the existing Checkout Idempotency-Key and request hash. If gift wrapping changes, the same key must conflict or replay based on the new request hash.

#### Step 5: Event contract

Add an optional field to `CheckoutStarted` first, if it is compatible:

```text
giftWrapping: {type, feeMinor}
```

For meaning-changing fields or state semantics, create a new event type or version.

Update:

- `contracts/events.go`
- `contracts/TOPICS.md`
- Checkout outbox writer
- Orders consumer
- Fulfilment/invoice consumers if needed.

#### Step 6: Failure behavior

If Fulfilment cannot support the gift instruction, should order placement fail or continue?

For an external carrier:

- use `OrderPaid` after order authority,
- add a fulfilment-specific failure state,
- do not fail the order payment because optional decoration data fails.

For a paid checkout invariant:

- reject it synchronously before Checkout commits.

#### Step 7: Observability

Add:

- route metric automatically through `httpx`,
- correlation propagation,
- a meaningful state transition in logs,
- DLQ/outbox alert coverage if the event is outbox-backed.

Do not add a high-cardinality customer ID to Prometheus labels.

#### Step 8: Tests

Add focused tests:

- Checkout request hash conflict,
- migration/quote behavior,
- order event consumer,
- duplicate gift-wrapping event,
- Fulfilment receiving the snapshot,
- event contract compatibility,
- gateway route/routing.

### Example feature: new payment provider

Do not modify Orders to know bank-specific fields.

Implement:

1. a provider adapter in Payments,
2. provider credentials/configuration,
3. provider webhook verification,
4. provider notification key,
5. stored provider order/reference,
6. `PaymentCaptured` contract only,
7. reconciliation route,
8. refund adapter,
9. gateway route for provider session,
10. web provider availability state.

Orders should continue interpreting `PaymentCaptured`, not “new-provider-captured.”

### Where to change

| Need | Files |
|---|---|
| public route | `services/gateway/cmd/gateway/main.go` |
| domain HTTP | `services/<domain>/cmd/<domain>/main.go` |
| database | `services/<domain>/cmd/<domain>/migrations/` |
| event type/payload | `contracts/events.go` |
| Kafka topic list | `contracts/TOPICS.md`, `docker-compose.yml` |
| consumer | `platform/eventbus/consumer.go` style in service |
| outbox | service transaction + `platform/eventbus/outbox.go` |
| web proxy | `web/app/api/.../route.ts` |
| UI | `web/app/...` |
| metrics/health | shared `platform/httpx` and compose config |
| tests | adjacent `main_test.go`, contract tests |

### Deployment checklist

- migration is backward compatible,
- new event is additive,
- consumers tolerate unknown fields,
- replay is safe,
- duplicate event is safe,
- DLQ is monitored,
- new route has request limits,
- authorization is verified,
- correlation is propagated,
- no cross-service database call appears,
- no secrets enter source control,
- health/readiness still represent actual dependencies.

---

## Chapter 13: Debugging Production-Like Problems

### General concept

Debugging distributed systems requires:

1. reproduce the symptom,
2. identify the affected aggregate,
3. determine the expected state,
4. inspect the local source of truth,
5. inspect integration evidence,
6. find the first divergence,
7. repair safely,
8. replay/idempotently reconcile,
9. prevent recurrence.

Do not start by changing code. Start at the event/ID boundary.

### Symptom: checkout returns 503

Check:

1. Gateway `GET /readyz`.
2. Gateway Redis rate limit.
3. Identity introspection.
4. Pricing readiness.
5. Checkout database pool.
6. structured logs with correlation ID.
7. gateway proxy timeout and upstream service status.

The 503 may be:

- Redis unavailable,
- identity unavailable,
- pricing unavailable,
- database unavailable,
- quote call timeout,
- upstream proxy outage.

The same HTTP status hides several dependencies.

### Symptom: checkout succeeded but order is missing

Check:

1. Checkout row and ID in `checkout-db`.
2. `checkout` outbox row and `published_at`.
3. Kafka `commerce.checkout.v1`.
4. Orders consumer group lag.
5. Orders `processed_events`.
6. Orders row by `checkout_id`.
7. Kafka `commerce.orders.v1`.

Start in Checkout, not in every service.

### Symptom: order is stuck pending inventory

Check:

1. Order state in `orders-db`.
2. `OrderPlaced` in Orders outbox.
3. Inventory `processed_events`.
4. Stock row availability.
5. Reservation rows.
6. `commerce.inventory.v1` for ReservationMade/Failed.
7. Orders inbox/consumer lag.

Possible outcomes:

- Kafka delivery stalled,
- event handler failed,
- stock is insufficient,
- order line not in event,
- duplicate event was incorrectly skipped,
- database transaction failed.

### Symptom: order is stuck pending payment

Check:

1. `fraud_decision`,
2. `inventory_reserved`,
3. fraud topic event,
4. inventory topic event,
5. Orders consumer processed IDs,
6. Orders outbox `PaymentRequested`,
7. Payments inbox and payment row.

The important invariant is that both gates must pass.

### Symptom: payment captured but order not paid

Check:

1. Payments payment state and provider reference,
2. `PaymentCaptured` outbox,
3. Inventory reservation state,
4. `ReservationConfirmed`,
5. Orders `captured_payment_id`,
6. Orders `reservation_confirmed`.

If capture exists but confirmation does not, the order should not become paid.

### Symptom: order paid but invoice/fulfilment missing

Check:

1. `OrderPaid` outbox in Orders,
2. Kafka order topic,
3. Fulfilment/Invoicing consumer lag,
4. `processed_events`,
5. shipment/invoice inbox/table,
6. outbox row in downstream service.

The downstream event may be processed without a visible outbox if the handler did not find its source row. Compare first IDs and correlation IDs.

### Symptom: email not delivered

Check:

1. `EmailRequested` payload,
2. Notifications `email_deliveries`,
3. status,
4. attempts,
5. `lease_until`,
6. `last_error`,
7. SMTP environment,
8. DLQ if EmailRequested failed decoding/handler logic.

No SMTP credentials means the service intentionally remains dormant.

### Local Compose debugging

```powershell
docker compose ps
docker compose logs gateway
docker compose logs orders
docker compose logs inventory
docker compose logs kafka
```

Useful Prometheus checks:

- `up`
- HTTP 5xx/latency
- Kafka consumer lag
- outbox age
- DLQ counter
- database pool waiting

Open Prometheus at `http://localhost:9090/alerts`.

### Safe recovery

For a known source event:

1. do not create a second outbox event manually unless it is a legitimate compensating fact,
2. fix the handler,
3. replay the DLQ or restore broker availability,
4. rely on event ID/inbox deduplication,
5. reconcile source state,
6. verify no duplicate side effect occurred.

For late or conflicting provider capture:

- preserve provider facts,
- reconcile them,
- use compensation/refund-required state,
- do not delete payment history.

---

## Chapter 14: Alternative Architectures and Trade-offs

### Modular monolith alternative

Benefits:

- simpler transactions,
- fewer network failures,
- easier local debugging,
- lower infrastructure cost.

Costs:

- scaling the whole application together,
- stronger module coupling,
- slower independent deployments,
- eventual team scaling can become painful.

ShopClass would be much simpler with one process and one database, but it would lose independent ownership.

### Shared database alternative

Benefits:

- cross-table joins,
- simpler queries,
- no projections.

Costs:

- ownership becomes unclear,
- migrations couple teams,
- transactions become cross-domain,
- service failure isolation is weaker.

ShopClass explicitly rejects cross-service database access.

### Direct synchronous alternative

Benefits:

- immediate consistency,
- simple flow diagrams.

Costs:

- cascading latency,
- service availability coupling,
- retry complexity,
- provider calls block HTTP requests.

Kafka is used for downstream facts, but Checkout/Pricing remains synchronous because checkout needs a definitive quote.

### Database outbox vs dual-write

Do not write database and Kafka in separate manual steps.

Without an outbox:

```text
database commit
Kafka publish
```

can lose events.

With an outbox:

```text
database commit includes event
relay retries Kafka
consumer deduplicates
```

is more durable.

### gRPC vs HTTP fallback

gRPC:

- typed,
- efficient,
- useful for repeated internal calls.

HTTP fallback:

- operationally simpler,
- slower,
- easier to diagnose.

ShopClass implements both for Pricing.

### Object storage alternative

Currently invoices and product URLs are stored in PostgreSQL or external URLs.

Production should consider:

- object storage for PDFs/images,
- CDN for public media,
- database metadata pointing to immutable object IDs,
- retention and deletion policy.

---

## Chapter 15: The Architecture Mentor's Checklist

Before changing the system, ask:

1. **Who owns this state?**
2. **What invariant must never break?**
3. **Is this fact or command?**
4. **What is synchronous and why?**
5. **What event must be published?**
6. **What is the event ID and aggregate key?**
7. **Is this operation idempotent?**
8. **How do I deduplicate a retry?**
9. **What state indicates this flow is incomplete?**
10. **What state indicates success?**
11. **What state indicates permanent failure?**
12. **What compensation is required?**
13. **How does a late event behave?**
14. **How do I trace the complete request?**
15. **Can a new event break an old consumer?**
16. **Will a consumer be able to rebuild state from Kafka?**
17. **What happens if Redis/Kafka/PostgreSQL/SMTP/provider is unavailable?**
18. **Which service's readiness should I change?**
19. **Can this feature be added without cross-database reads?**
20. **What should I verify in production, not only in unit tests?**

If you cannot answer these, the feature is not ready for implementation even if the route is simple.

---

## Progressive Learning Exercises

### Beginner

1. List one owner, database, route, and event for Catalog.
2. Open `docker-compose.yml` and match every service port to its health check.
3. Trace `/v1/products` from Next.js to PostgreSQL.
4. Trace `/v1/quotes` and identify why it is synchronous.

### Intermediate

1. Trace a checkout ID and explain why it differs from the order ID.
2. Explain the fraud/inventory race in Orders.
3. Identify the state flags that make `OrderPaid` possible.
4. Add a new optional event field and explain compatibility.

### Advanced

1. Simulate Kafka redelivery of `PaymentCaptured` and inventory confirmation.
2. Simulate order cancellation arriving after capture.
3. Design a gift-wrapping feature.
4. Design an idempotent carrier callback.
5. Explain how to add a second Kafka replica and partitions safely.

### Production debugging

1. Given an order stuck `PENDING_PAYMENT`, produce a five-service diagnosis.
2. Given an outbox row older than five minutes, identify the first checks.
3. Given a payment capture but no paid order, compare Orders and Inventory state.
4. Given an email stuck `SENDING`, explain lease and retry recovery.

---

## Final engineering model

The ShopClass architecture can be summarized as:

```text
Browser/UI
  -> thin public proxy
  -> domain command
  -> local transaction
  -> outbox event
  -> Kafka
  -> idempotent consumer
  -> local projection/state
  -> outbox event
  -> downstream saga state
```

The central lesson is that a microservice is not merely a server. It is:

> an owner of state, a guard of invariants, an adapter for communication, and a participant in retries and recovery.

Learn the system by following state transitions, not by memorizing service names.
