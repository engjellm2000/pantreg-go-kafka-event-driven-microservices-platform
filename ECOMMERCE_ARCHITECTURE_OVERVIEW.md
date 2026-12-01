# ShopClass E-commerce Architecture Overview

## Scope and evidence

This document describes the implementation present in this repository as of 2026-11-29. It distinguishes:

- **Implemented**: source code, routes, databases, events, and deployment wiring exist.
- **Partial**: some behavior exists, but a complete workflow or production capability is absent.
- **Planned**: described in repository documentation or roadmap but not implemented in the working code.
- **Unidentified**: the repository does not contain enough evidence to decide.

Primary evidence comes from `README.md`, `ARCHITECTURE.md`, `DESIGN.md`, `PRODUCT.md`, `docker-compose.yml`, `contracts/`, `platform/`, `services/`, `web/`, `apps/ios/`, `monitoring/`, CI, and infrastructure manifests.

## 1. Project overview

### What it does

ShopClass is an Albanian-first, multi-seller e-commerce marketplace. Customers browse published products, compare ShopClass-owned and partner listings, maintain a browser or account wishlist/cart, create an immutable price quote, start a checkout, place an order, choose a payment method, track fulfilment, receive invoices, and request returns. Sellers can apply for approval and submit listings. Administrators can approve sellers and listings and decide fraud and return cases.

The repository contains a working backend vertical slice rather than a complete general-marketplace platform.

### Business model and purpose

- The business sells its own inventory and lists approved partner/seller products.
- Sellers are represented by a legal/store identity, with owner, manager, or staff membership.
- Catalog, order, inventory, payment, fulfilment, invoicing, commission, and settlement domains are separated.
- The public catalog is in Albanian and the payment experience is designed for the Kosovo/Albanian banking environment.
- Payments include COD, a hosted Raiffeisen RaiAccept flow, and several installment-financing request types. The installment types are currently requests/saga states, not bank-approved financing integrations.

### Users and platforms

- **Customers**: browse, sign in or check out as a guest, manage addresses and profile, cart/wishlist, checkout, track orders, view invoices, submit reviews, and return items.
- **Sellers**: apply, view a dashboard, create/edit listings, and submit listings for moderation.
- **Administrators**: approve or suspend sellers, approve/reject/suspend listings, review fraud, review payments, and review/decide returns.
- **Web**: Next.js storefront and account/seller/admin surfaces.
- **Mobile web**: responsive Next.js UI.
- **iOS**: partial SwiftUI foundation that currently loads the public products endpoint.

Android and a complete native payment/auth/cart/fulfilment iOS implementation are not present.

### Main capabilities

Implemented or partially implemented:

- Public catalog, pagination/cursors, search and typeahead.
- Browser-persisted cart and account wishlist.
- Identity: password registration/login, email verification, Google/Apple/Facebook OAuth, sessions, profile, addresses.
- Seller applications and listing moderation.
- Price projections and 15-minute immutable quotes.
- Idempotent checkout and order placement.
- Inventory reservation and confirmation/expiry.
- Fraud rules and administrator review.
- COD, card-hosted Raiffeisen, and finance-request payment methods.
- Payment capture, reconciliation, refund initiation/verification.
- Order state projection, fulfilment, tracking, and returns.
- Invoices: draft from placed order, PDF generated after `OrderPaid`, PDF download, and email request.
- Reviews based on paid purchases.
- Commissions and settlements.
- Analytics event projection and popular-product signals.
- Notifications with SMTP delivery, retry lease, and DLQ processing.

The `apps/ios/` implementation is a partial foundation, not a second complete platform.

### Technology

- **Backend**: Go 1.27
- **Web**: Next.js App Router, React, TypeScript
- **Database**: PostgreSQL 17
- **Messaging**: Apache Kafka, `segmentio/kafka-go`
- **Cache/rate limiter**: Redis
- **RPC**: gRPC for pricing quotation calls
- **HTTP**: standard Go `net/http`, reverse proxy via `httputil`
- **Security**: Argon2id, HMAC gateway secrets, opaque server-side sessions
- **Payments**: Raiffeisen RaiAccept HTTP integration
- **Email**: SMTP
- **Observability**: Prometheus, custom metrics, structured access logs, Kafka exporter
- **Deployment**: Docker Compose, Kustomize gateway manifest, partial Helm metadata
- **Mobile**: SwiftUI/iOS 17
- **CI**: GitHub Actions

Key Go dependencies are declared in `go.mod`: `pgx`, `kafka-go`, `go-redis`, gRPC/protobuf, OAuth2/OIDC, and `golang.org/x/crypto`.

## 2. Architecture overview

### Style

The system is an **event-driven microservice vertical slice** assembled as a Go monorepo.

It is not a modular monolith: each backend domain is a separate executable, migration set, PostgreSQL database, and Kafka contract. It is also not a production-complete microservice platform: several local HTTP calls, shared infrastructure, and a 20-service Compose stack are optimized for development and demonstration.

The architecture follows a practical hexagonal/ports-and-adapters shape:

- HTTP/gRPC/Kafka handlers are inbound adapters.
- State-changing logic is in each service's `cmd/<service>/main.go` and adjacent files.
- PostgreSQL repositories are the outbound persistence adapter.
- Kafka outbox/relay and HTTP clients are outbound integration adapters.
- `contracts/` and `platform/` provide shared wire types and infrastructure.

### System boundaries

```mermaid
flowchart LR
  Customer[Customer browser] --> Web[Next.js storefront / API routes]
  Seller[Seller browser] --> Web
  Admin[Administrator browser] --> Web
  iOS[iOS foundation] --> Gateway
  Web --> Gateway[Go API Gateway]

  Gateway --> Identity
  Gateway --> Catalog
  Gateway --> Search
  Gateway --> Cart
  Gateway --> Pricing
  Gateway --> Checkout
  Gateway --> Orders
  Gateway --> Inventory
  Gateway --> Payments
  Gateway --> Fraud
  Gateway --> Fulfilment
  Gateway --> Invoicing
  Gateway --> Reviews
  Gateway --> Sellers
  Gateway --> Analytics
  Gateway --> Commissions
  Gateway --> Settlements

  Gateway -->|X-Customer-ID / X-Principal-Role| Services[Downstream services]

  subgraph State[PostgreSQL per service]
    Identity[(identity)]
    Catalog[(catalog)]
    Search[(search)]
    Cart[(cart)]
    Pricing[(pricing)]
    Checkout[(checkout)]
    Orders[(orders)]
    Inventory[(inventory)]
    Payments[(payments)]
    Fraud[(fraud)]
    Fulfilment[(fulfilment)]
    Invoicing[(invoicing)]
    Reviews[(reviews)]
    Sellers[(sellers)]
    Analytics[(analytics)]
    Commissions[(commissions)]
    Settlements[(settlements)]
  end

  Identity -.-> State
  Catalog -.-> State
  Search -.-> State
  Cart -.-> State
  Pricing -.-> State
  Checkout -.-> State
  Orders -.-> State
  Inventory -.-> State
  Payments -.-> State
  Fraud -.-> State
  Fulfilment -.-> State
  Invoicing -.-> State
  Reviews -.-> State
  Sellers -.-> State
  Analytics -.-> State
  Commissions -.-> State
  Settlements -.-> State

  Gateway --- Redis[(Redis)]
  Kafka[Kafka] --> Services
  Services --> Kafka
  Payments --> RaiAccept[Raiffeisen RaiAccept]
  Identity --> OAuth[Google / Apple / Facebook]
  Notifications --> SMTP[SMTP provider]
  Prometheus[Prometheus] --> Gateway
  Prometheus --> Services
```

Incoming web requests enter Next.js route handlers under `web/app/api/`. These proxy to `COMMERCE_GATEWAY_URL`, normally `http://gateway:8080` in Compose. The gateway reverse-proxies `/v1/*` prefixes to service ports, resolves sessions, adds trusted customer/role headers, applies rate limits, and propagates correlation/trace headers.

The gateway's route table is in `services/gateway/cmd/gateway/main.go`. A browser-supplied `X-Customer-ID` or role is stripped, so downstream identity comes from gateway introspection or a derived guest identity. Provider webhooks are exceptions: they are public routes but are authenticated with provider-specific/signed webhook data.

### Architecture patterns

- Database-per-service.
- Transactional outbox.
- At-least-once Kafka delivery.
- Idempotent inbox/`processed_events` handling.
- Saga-style checkout/order progression.
- Event-fed read-model projections.
- Server-side immutable checkout/quote snapshots.
- Opaque session cookies and gateway session resolution.
- Conditional inventory updates and PostgreSQL row/advisory locks.
- Idempotency records for public write endpoints.
- BFF-like Next.js API proxy routes.
- Catalog/search denormalization for read performance.

## 3. Microservices deep dive

### Gateway

- **Purpose**: public HTTP edge and reverse proxy.
- **Port/DB**: `8080`, no database.
- **Files**: `services/gateway/cmd/gateway/main.go`, tests in `main_test.go`.
- **Responsibilities**: route `/v1/*` calls; session introspection; guest identity derivation; rate limiting; trusted proxy handling; mutation Origin/CSRF checks; correlation and trace propagation.
- **Routes**: proxies catalog, identity, cart/wishlist, checkout, quotes, orders, inventory, payments, fraud, fulfilment, invoicing, search, reviews, sellers, commissions, settlements, analytics, and order-processing.
- **Communication**: synchronous HTTP to identity and backend services; Redis for fixed-window limits.
- **Security**: strips browser identity headers, derives `X-Customer-ID`, `X-Principal-Role`, and customer email where permitted.
- **Why separate**: centralizes public routing and tenant/session interpretation without owning commerce domain state.

### Identity

- **Purpose**: accounts, credentials, profiles, addresses, sessions, roles, verification, OAuth.
- **Port/DB**: `8090`, `identity`.
- **Files**: `services/identity/cmd/identity/{main.go,oauth.go}`, migration `001_initial.sql`.
- **Routes**: `/v1/auth/register`, `/verify-email`, `/login`, `/logout`, `/password`, `/me`, `/profile`, `/addresses`, OAuth start/callback/provider list, `/introspect`.
- **Database**: `users`, `user_profiles`, `customer_addresses`, `sessions`, `oauth_states`, `oauth_identities`, `verification_tokens`, `roles`, `user_roles`, `outbox`.
- **Password**: Argon2id with a configured password pepper.
- **Session**: opaque random session token, SHA-256 token hash in PostgreSQL, `HttpOnly` cookie, configurable Secure/SameSite behavior.
- **OAuth**: Google, Apple, and Facebook; provider availability is independently configured.
- **Events**: publishes `commerce.notifications.v1.EmailRequested` for verification and notification emails.
- **Why separate**: credential lifecycle and RBAC are security-sensitive and distinct from checkout/order data.

### Catalog

- **Purpose**: product write model and public/read API.
- **Port/DB**: `8081`, `catalog`.
- **Routes**: public and seller/admin product routes in `main.go`.
- **Database**: `products`, `outbox`, `processed_events`.
- **Key behavior**: seller listing resolution via `sellers` internal HTTP API; listing status; published-only public listings; seller and admin moderation.
- **Consumers**: `marketplace.sellers.v1` (`SellerSuspended`) so seller suspension suspends listings.
- **Producer**: `commerce.catalog.v1` (`ProductPublished`, `ProductUnpublished`).
- **External call**: `GET http://sellers:8093/internal/seller/resolve` with `X-Gateway-Auth`.
- **Why separate**: catalog is an independently deployable write model and public source for search/pricing projections.

### Pricing

- **Purpose**: authoritative price read model and immutable checkout quotes.
- **Port/DB**: `8089` HTTP, `9089` gRPC, `pricing`.
- **Routes**: `/v1/prices`, `/v1/quotes`, quote retrieval and consumption.
- **Database**: `prices`, `quotes`, `processed_events`, `outbox`.
- **Consumers**: `commerce.catalog.v1` ProductPublished/ProductUnpublished.
- **Producer**: `commerce.pricing.v1` QuoteCreated/PricePublished.
- **Sync communication**: Checkout can call HTTP or gRPC (`platform/pricingrpc`).
- **Quote invariant**: lines and prices are copied into a 15-minute quote. Checkout cannot use an expired or consumed quote.
- **Why separate**: quote immutability and authoritative prices must not be derived from browser/cart state.

### Checkout

- **Purpose**: checkout boundary and idempotent command.
- **Port/DB**: `8085`, `checkout`.
- **Routes**: `POST /v1/checkouts`, `GET /v1/checkouts/{id}`.
- **Database**: `checkouts`, `idempotency_records`, `processed_events`, `outbox`.
- **Sync call**: resolves and consumes a quote through HTTP or gRPC to Pricing.
- **Producer**: `commerce.checkout.v1.CheckoutStarted`.
- **Behavior**: stores contact/delivery snapshots, normalizes COD/Raiffeisen/installment methods, and commits checkout plus outbox atomically.
- **Why separate**: acts as the customer-facing payment/cart-to-order boundary and makes checkout retries safe.

### Orders

- **Purpose**: order authority and checkout saga coordinator.
- **Port/DB**: `8083`, `orders`.
- **Routes**: place/list/get/cancel orders.
- **Database**: `orders`, `order_lines`, `idempotency_records`, `processed_events`, `outbox`.
- **Consumers**: CheckoutStarted, InventoryReservationMade/Failed/Expired/Confirmed/ConfirmationFailed, FraudAssessmentCompleted, PaymentCaptured/PaymentRefunded.
- **Producer**: `commerce.orders.v1` (Placed, Cancelled, Failed, Paid, compensation required).
- **Key invariant**: emits `PaymentRequested` only after fraud and inventory gates allow it; emits `OrderPaid` only after capture plus whole-order inventory confirmation.
- **Why separate**: the order aggregate is the order/payment state authority and event coordinator.

### Inventory

- **Purpose**: stock ledger, reservations, expiry, stock alerts.
- **Port/DB**: `8082`, `inventory`.
- **Routes**: stock availability/upsert, stock alerts, reservations.
- **Database**: `stock`, `reservations`, `stock_alerts`, `processed_events`, `outbox`.
- **Consumers**: `commerce.orders.v1` placed/cancelled/failed, `commerce.payments.v1` captured.
- **Producer**: `commerce.inventory.v1` Made/Failed/Expired/Confirmed/ConfirmationFailed.
- **Mechanisms**: row locks, advisory transaction locks, all-lines atomic reservation, 15-minute expiry, conditional updates.
- **Why separate**: overselling and reservation expiry need transaction and locking isolation.

### Payments

- **Purpose**: provider-facing payment state, capture reconciliation, and refund reconciliation.
- **Port/DB**: `8084`, `payments`.
- **Routes**: generic/hosted provider webhooks, payment provider discovery, Raiffeisen session creation, reconciliation, refund.
- **Database**: `payments`, `refunds`, `cancelled_orders`, `failed_orders`, `provider_notifications`, `processed_events`, `outbox`.
- **Consumer**: `commerce.payments.v1.PaymentRequested` and order cancel/failure/compensation events.
- **Producer**: `commerce.payments.v1.PaymentCaptured` and `PaymentRefunded`.
- **External integration**: Raiffeisen RaiAccept access-token, hosted order, transaction verification, and refund APIs.
- **Why separate**: provider credentials, PCI boundary, provider reconciliation, and refund mechanics should not leak into Orders/Catalog.

### Fraud

- **Purpose**: explainable baseline fraud assessment and review queue.
- **Port/DB**: `8099`, `fraud`.
- **Routes**: administrator fraud case list and decision.
- **Database**: `fraud_assessments`, `processed_events`, `outbox`.
- **Consumer**: `commerce.orders.v1` placed/cancelled/failed/paid.
- **Producer**: `commerce.fraud.v1.AssessmentCompleted`.
- **Rules**: fifth order in one hour for a customer or basket of ten or more items causes `REVIEW`; decisions can be `ALLOW`, `REVIEW`, `DENY`, or `CLOSED`.
- **Why separate**: risk policy can evolve independently from order state and can block payment without owning payment.

### Fulfilment

- **Purpose**: shipment state, tracking, and returns.
- **Port/DB**: `8094`, `fulfilment`.
- **Routes**: fulfilment list/get/status, customer and administrator return routes.
- **Database**: `shipments`, `return_requests`, `processed_events`, `outbox`.
- **Consumer**: `commerce.orders.v1` placed/cancelled/failed/compensation/paid.
- **Producer**: `commerce.fulfilment.v1` Created/Updated.
- **States**: `AWAITING_PAYMENT -> READY -> DISPATCHED -> IN_TRANSIT -> DELIVERED`, with cancellation and direct dispatch-to-delivery support.
- **Why separate**: physical delivery and returns have independent operational state and external carrier adapters.

### Invoicing

- **Purpose**: customer invoice projection and PDF issuance.
- **Port/DB**: `8092`, `invoicing`.
- **Routes**: invoice list/get/PDF.
- **Database**: `invoices`, `invoice_lines`, `captured_payments`, `processed_events`, `outbox`.
- **Consumer**: `commerce.orders.v1` placed (draft) and paid (issue).
- **Producer**: `commerce.invoicing.v1.InvoiceIssued` and `commerce.notifications.v1.EmailRequested`.
- **PDF**: generated as immutable bytes and SHA-256 stored in PostgreSQL.
- **Status**: **Partial** fiscal invoice: the repository explicitly says this is not a fiscal/tax invoice until fiscalization policy and an approved adapter exist.

### Notifications

- **Purpose**: durable, idempotent transactional email delivery.
- **Port/DB**: `8091`, `notifications`.
- **Routes**: health/metrics only; no public delivery API.
- **Database**: `email_deliveries`, `delivered_events`.
- **Consumer**: `commerce.notifications.v1.EmailRequested`.
- **Producer**: no domain integration event; outbound SMTP.
- **Retry behavior**: bounded attempts, explicit lease, five failures move to `DEAD`, SMTP dormant until credentials exist.
- **Why separate**: provider retry and delivery history are independent of the domain event transaction.

### Cart

- **Purpose**: server-side cart and account wishlist aggregate.
- **Port/DB**: `8088`, `cart`.
- **Routes**: cart create/get/upsert lines and wishlist add/list/remove.
- **Database**: `carts`, `cart_lines`, `wishlist_items`, `outbox`.
- **Producer**: `commerce.cart.v1.CartUpdated`.
- **Client behavior**: the Next.js cart is primarily browser local-storage with Web Locks; the backend cart API exists but is not the main checkout source in the current web flow.
- **Why separate**: mutable customer lines can be short-lived and independent of order authority.

### Search

- **Purpose**: event-fed search/typeahead read model.
- **Port/DB**: `8095`, `search`.
- **Routes**: `/v1/search`, `/v1/search/suggestions`.
- **Database**: `search_products`, `processed_events`.
- **Consumer**: `commerce.catalog.v1` published/unpublished.
- **Implementation**: PostgreSQL projection with ranking and bounded filters.
- **Why separate**: search state can be rebuilt independently and excluded from checkout correctness.

### Sellers

- **Purpose**: seller application, membership, approval, suspension.
- **Port/DB**: `8093`, `sellers`.
- **Routes**: seller application/dashboard, administrator list/approve/suspend, internal seller resolve.
- **Database**: `sellers`, `seller_users`, `outbox`.
- **Producer**: `marketplace.sellers.v1` Submitted/Approved/Suspended.
- **Why separate**: marketplace tenant identity and moderation are distinct from product moderation and catalog ownership.

### Reviews

- **Purpose**: customer reviews and moderation.
- **Port/DB**: `8096`, `reviews`.
- **Routes**: public product reviews, my reviews, submit, administrator moderation.
- **Database**: `verified_purchases`, `reviews`, `processed_events`, `outbox`.
- **Consumer**: `commerce.orders.v1` paid.
- **Producer**: `commerce.reviews.v1` Submitted/Moderated.
- **Why separate**: review/social content can be moderated and scaled separately from commerce transactions.

### Analytics

- **Purpose**: operational/commerce event projection.
- **Port/DB**: `8087`, `analytics`.
- **Routes**: event list and popular-paid-products.
- **Database**: `analytics_events`, `analytics_purchase_lines`, `analytics_paid_orders`, `analytics_product_interest_daily`.
- **Consumers**: catalog, inventory, checkout, orders, payments, order-processing, fulfilment, and invoicing topics.
- **Why separate**: analytics must not block or contaminate transactional reads.

### Order-processing

- **Purpose**: monotonic saga-state projection.
- **Port/DB**: `8086`, `order-processing`.
- **Route**: `/v1/order-workflows/{id}`.
- **Database**: `order_workflows`, `processed_events`, `outbox`.
- **Consumers**: orders and inventory.
- **States**: processing/awaiting payment/ready for fulfilment/failed/cancelled/refund required.
- **Why separate**: operational projection and saga diagnostics are distinct from the Orders authority.

### Commissions

- **Purpose**: calculate seller commission entries from paid orders.
- **Port/DB**: `8097`, `commissions`.
- **Route**: `/v1/commissions`.
- **Database**: `commission_entries`, `processed_events`, `outbox`.
- **Consumer**: `commerce.orders.v1.OrderPaid`.
- **Producer**: `commerce.commissions.v1.CommissionCalculated`.
- **Why separate**: seller economics are derived records and are independent of checkout.

### Settlements

- **Purpose**: seller balances, ledger, and payout batches.
- **Port/DB**: `8098`, `settlements`.
- **Routes**: balances and payout batch creation.
- **Database**: `seller_balances`, `ledger_entries`, `payout_batches`, `processed_events`, `outbox`.
- **Consumer**: `commerce.commissions.v1.CommissionCalculated`.
- **Producer**: `commerce.settlements.v1.SettlementCreated`.
- **Why separate**: seller financial settlement is a downstream accounting workflow.

### Next.js storefront

- **Purpose**: public web UI, customer/seller/admin pages, and server-side gateway proxy/BFF.
- **Files**: `web/app/`, `web/app/api/`.
- **Main pages**: home/category/search/products/cart/checkout/account/orders/login/verify/seller/admin.
- **Capabilities**: sample catalog fallback, browser cart, saved checkout profile, account address prefill, search, wishlist, reviews, stock alerts, invoice download, checkout and tracking.
- **It is not a domain authority**: prices, stock, checkout, and order state are revalidated at backend services.

### iOS foundation

- **Purpose**: SwiftUI customer marketplace foundation.
- **File**: `apps/ios/Sources/ShopClass/MarketplaceView.swift`.
- **Status**: **Partial**. It has a product model and loads `GET /v1/products`, but points to a placeholder API origin and has no complete auth/cart/checkout implementation.

## 4. Service communication and data flow

### Synchronous communication

| From | To | Protocol | Purpose |
|---|---|---|---|
| Next.js | Gateway | HTTP | all public web BFF operations |
| Gateway | Identity | HTTP | session introspection |
| Gateway | Backend services | HTTP reverse proxy | public APIs |
| Checkout | Pricing | gRPC, with HTTP fallback | get and consume quote |
| Catalog | Sellers | HTTP | resolve whether a seller is approved |
| Payments | Raiffeisen RaiAccept | HTTPS | hosted card-session/refund/transaction APIs |
| Identity | Google/Apple/Facebook | HTTPS OAuth | sign-in |
| Notifications | SMTP | SMTP | email delivery |

The normal boundary is HTTP; gRPC is configured only for Pricing and supports an HTTP fallback.

### Asynchronous communication

Every producer writes JSON to a service-owned outbox in the same PostgreSQL transaction as the state change. `platform/eventbus/outbox.go` polls every 500 ms, publishes pending records with Kafka require-all acknowledgments, and only then marks `published_at`. Pending events preserve order per topic and aggregate key.

Consumer handling uses `eventbus.Consume`, bounded 5-attempt exponential retry, Kafka offset commits only after handler success, and a `<source-topic>.dlq` after exhaustion. DLQ records preserve key/value plus original topic, attempt, error, and failed timestamp. Replaying is a CLI operation.

### Implemented topic graph

| Topic | Producers | Consumers |
|---|---|---|
| `commerce.catalog.v1` | Catalog | Pricing, Search, Analytics |
| `commerce.inventory.v1` | Inventory | Orders, Order-processing, Notifications, Analytics |
| `commerce.orders.v1` | Orders | Payments, Inventory, Order-processing, Fulfilment, Invoicing, Notifications, Fraud, Commissions, Reviews, Analytics |
| `commerce.checkout.v1` | Checkout | Orders, Analytics |
| `commerce.payments.v1` | Payments | Orders, Inventory, Analytics |
| `commerce.order-processing.v1` | Order-processing | Notifications, Analytics |
| `commerce.fulfilment.v1` | Fulfilment | Notifications, Analytics |
| `commerce.cart.v1` | Cart | Pricing (Contract declared), Analytics |
| `commerce.pricing.v1` | Pricing | Checkout, Analytics |
| `commerce.notifications.v1` | Identity, Invoicing, Inventory | Notifications |
| `commerce.invoicing.v1` | Invoicing | Analytics |
| `commerce.reviews.v1` | Reviews | none |
| `commerce.commissions.v1` | Commissions | Settlements |
| `commerce.settlements.v1` | Settlements | none |
| `marketplace.sellers.v1` | Sellers | Catalog |
| `commerce.fraud.v1` | Fraud | Orders |

The source of truth for payload shape is `contracts/events.go` and `contracts/cart_pricing.go`. Every event is `contracts.Event[T]`-style JSON with `id`, `type`, `version`, `occurredAt`, `producer`, aggregate metadata, `correlationId`, `causationId`, an optional W3C `traceparent` (the producing span, so consumer spans nest under it in Jaeger), Kafka `key`, and `data`.

### Authentication between services

- Browser identity is never trusted from downstream headers.
- The gateway calls Identity `/v1/auth/introspect` with `X-Gateway-Auth` and forwards the session cookie.
- The gateway sets `X-Customer-ID`, `X-Principal-Role`, and a verified email for explicitly allowed stock-alert routes.
- Catalog's internal seller resolution also expects `X-Gateway-Auth`.
- Backend-to-backend communication has no mutual TLS or workload identity in Compose.

### Important sequence: browse/search

```mermaid
sequenceDiagram
  participant C as Customer
  participant W as Next.js
  participant G as Gateway
  participant CAT as Catalog
  participant DB as Catalog PostgreSQL
  participant K as Kafka
  participant S as Search
  C->>W: Open/search
  W->>G: GET /api/products or /api/search
  G->>CAT: GET /v1/products
  CAT->>DB: Published listing query
  DB-->>CAT: Products
  CAT-->>G: JSON
  G-->>W: JSON
  W-->>C: Render catalog

  CAT->>DB: Approve listing + outbox
  DB-->>K: relay publishes ProductPublished
  K->>S: consume ProductPublished
  S->>S: upsert search projection
```

When live catalog data is empty/unavailable, Next.js uses clearly labelled sample products and disables purchasing. Search is event-fed and does not query Catalog live.

### Important sequence: checkout and order

```mermaid
sequenceDiagram
  participant C as Customer
  participant W as Next.js
  participant G as Gateway
  participant P as Pricing
  participant CO as Checkout
  participant K as Kafka
  participant O as Orders
  participant I as Inventory
  participant F as Fraud

  C->>W: Submit cart and address
  W->>G: POST /v1/quotes
  G->>P: create immutable quote
  P-->>G: 201 quote
  G-->>W: quote
  W->>G: POST /v1/checkouts
  G->>CO: same Idempotency-Key
  CO->>P: fetch and consume quote
  CO->>CO: persist checkout + outbox
  CO-->>C: 202 checkout ID
  CO-)K: CheckoutStarted
  K->>O: consume CheckoutStarted
  O->>O: create order PENDING_INVENTORY
  O-)K: OrderPlaced
  K->>I: reserve all lines
  K->>F: assess risk
  I->>I: atomically lock stock and reserve
  I-)K: ReservationMade or ReservationFailed
  F->>F: persist result
  F-)K: FraudAssessmentCompleted
  K->>O: both projections/reconciliations
  alt Fraud allows and inventory reserves
    O-)K: PaymentRequested
  else Fraud denies or inventory fails
    O->>O: FAIL order
  end
```

The customer receives the Checkout ID, not the eventually created Order ID.

### Important sequence: COD

```mermaid
sequenceDiagram
  participant C as Customer
  participant O as Orders
  participant K as Kafka
  participant P as Payments
  participant I as Inventory
  participant F as Fulfilment

  O-)K: PaymentRequested COD
  K->>P: create pending COD payment record
  Note over P: There is no external capture for COD.
  C-->>F: Cash is collected later; no automatic capture event is implemented
```

COD is represented in `PaymentRequested`, but the repository does not implement a separate COD capture API or event. Its shipment can become READY only when an `OrderPaid` event exists, so local full operational completion for COD is therefore **partial** and depends on a future capture/paid transition not described by a standalone COD flow.

### Important sequence: payment capture

```mermaid
sequenceDiagram
  participant Bank as RaiAccept
  participant P as Payments
  participant DB as Payments PostgreSQL
  participant K as Kafka
  participant O as Orders
  participant I as Inventory
  participant F as Fulfilment
  participant INV as Invoicing

  Bank->>P: signed webhook
  P->>P: verify key/signature/state
  P->>DB: idempotently insert notification/capture
  P->>DB: transition payment CAPTURED
  P-)K: PaymentCaptured
  K->>I: confirm all reservations
  K->>O: reconcile capture
  I->>I: confirm active reservations or emit failure
  I-)K: ReservationConfirmed/ConfirmationFailed
  O->>O: require capture + reservation confirmation
  alt both committed
    O-)K: OrderPaid
    K->>F: move shipment READY
    K->>INV: issue invoice/PDF
  else capture late or reservation no longer active
    O->>O: REFUND_REQUESTED/compensation
  end
```

The actual capture authority is Orders: a captured payment alone does not mark an order paid.

### Inventory and order status

The inventory service reserves the complete order atomically. All stock rows for the order are sorted and locked before quantities change. A reservation expires after 15 minutes. Payment capture confirms active holds. If capture arrives after failure/cancellation or no active reservation, Orders marks compensation/refund-required instead of silently paying.

### Error, retry, and idempotency handling

- Public write endpoints use scoped idempotency records keyed by principal, endpoint, and key.
- A repeated request with the same hash replays the stored status/body.
- Different request payloads under the same key return conflict.
- Concurrent/in-progress replay returns conflict.
- Kafka consumers retry handlers five times with backoff.
- DLQ exhaustion commits the source offset after the DLQ publication succeeds.
- Outbox publishes pending records in topic/key order and uses a database transaction for mark-published.
- Redis unavailable causes gateway rate-limited scopes to return 503, rather than bypass limits.
- HTTP services use bounded request, dial, header, response, and keepalive limits.
- A `PaymentCaptured` duplicate is handled by provider notification/reference checks.

## 5. Database architecture

### Ownership

One PostgreSQL database/container is assigned to each state-owning service in `docker-compose.yml`.

| Database | Service owner | Main tables |
|---|---|---|
| `identity` | Identity | users, profiles, addresses, sessions, OAuth, verification, roles, outbox |
| `catalog` | Catalog | products, outbox, processed_events |
| `pricing` | Pricing | prices, quotes, outbox, processed_events |
| `checkout` | Checkout | checkouts, idempotency_records, processed_events, outbox |
| `orders` | Orders | orders, order_lines, idempotency_records, processed_events, outbox |
| `inventory` | Inventory | stock, reservations, stock_alerts, processed_events, outbox |
| `payments` | Payments | payments, refunds, cancelled/failed order markers, notifications, outbox |
| `fraud` | Fraud | fraud_assessments, processed_events, outbox |
| `fulfilment` | Fulfilment | shipments, return_requests, processed_events, outbox |
| `invoicing` | Invoicing | invoices, invoice_lines, captured_payments, processed_events, outbox |
| `cart` | Cart | carts, cart_lines, wishlist_items, outbox |
| `search` | Search | search_products, processed_events |
| `sellers` | Sellers | sellers, seller_users, outbox |
| `reviews` | Reviews | verified_purchases, reviews, processed_events, outbox |
| `analytics` | Analytics | event/audit and paid-product projections |
| `order_processing` | Order-processing | order_workflows, processed_events, outbox |
| `commissions` | Commissions | commission_entries, processed_events, outbox |
| `settlements` | Settlements | balances, ledger_entries, payout_batches, processed_events, outbox |
| `notifications` | Notifications | email_deliveries, delivered_events |

No service reads or writes another service's database. PostgreSQL instance separation is logical in Compose rather than one server per database.

### Simplified ER relationships

```mermaid
erDiagram
  ORDERS ||--|{ ORDER_LINES : contains
  ORDERS ||--|| IDEMPOTENCY_RECORDS : replay
  ORDERS ||--o{ OUTBOX : emits
  INVENTORY_STOCK ||--o{ RESERVATIONS : holds
  PAYMENTS ||--o{ REFUNDS : has
  FRAUD_ASSESSMENTS ||--|| ORDERS : assesses
  SHIPMENTS ||--o{ RETURN_REQUESTS : receives
  INVOICES ||--|{ INVOICE_LINES : contains
  USERS ||--|| USER_PROFILES : has
  USERS ||--o{ CUSTOMER_ADDRESSES : has
  USERS ||--o{ SESSIONS : has
  SELLERS ||--o{ SELLER_USERS : membership
  PRODUCTS ||--o{ REVIEWS : receives
  COMMISSION_ENTRIES }o--|| SELLER_BALANCES : settles
```

Cross-service relationships are represented by IDs and events, not database foreign keys. This is intentional, because cross-database foreign keys would break database ownership.

### Migrations and constraints

Migrations live at `services/<service>/cmd/<service>/migrations/`. Most services use `001_initial.sql`; `settlements` also has `002_balance_currency.sql`.

Important constraints:

- Money uses integer minor units or `BIGINT`, never floating point.
- Stock, reservation, order, line, quote, and payment quantities/prices use database checks.
- Orders and fraud status fields use `CHECK` constraints.
- Idempotency records use principal/endpoint/key uniqueness.
- Catalog listing status has explicit DRAFT/PENDING_REVIEW/PUBLISHED/REJECTED/SUSPENDED states.
- Published catalog indexes include category/currency/merchant and seller listing indexes.
- Customer and date indexes support account order/address and workflow reads.
- Search is a projection table and can be rebuilt.

Migrations are embedded in service startup logic and should be treated as coupled with application images.

### Consistency

- State + outbox: local PostgreSQL transaction.
- Consumer state + inbox: local PostgreSQL transaction.
- Cross-service workflow: Kafka saga plus monotonic state checks.
- Inventory overselling: conditional quantity updates and row/advisory locks.
- Payment capture: idempotent provider notification and conflicting reference checks.
- Orders paid: both capture and inventory-confirmation state are required.
- No distributed ACID transaction is implemented.

## 6. Complete feature inventory

### Customer

| Feature | Service | APIs/events | Status |
|---|---|---|---|
| Registration, verification, login/logout | Identity, Gateway, Next.js | `/v1/auth/*`, `EmailRequested` | Implemented |
| Google/Apple/Facebook login | Identity | `/v1/auth/oauth/*` | Partial: code and envs exist; provider credentials required |
| Profile and addresses | Identity | `/v1/auth/profile`, `/addresses` | Implemented |
| Browse public catalog | Catalog, Gateway, Next.js | `GET /v1/products` | Implemented |
| Search/typeahead | Search, Gateway, Next.js | `/v1/search*` | Implemented |
| Product detail/related products | Catalog, Next.js, Analytics | Catalog and analytics APIs | Implemented with heuristic/recommendation logic |
| Browser cart | Next.js local storage | none to backend | Implemented |
| Server cart/wishlist | Cart | `/v1/carts`, `/v1/wishlists` | Implemented backend; Next.js wishlist migration exists |
| Quote creation | Pricing | `POST /v1/quotes`, `QuoteCreated` | Implemented |
| Checkout | Checkout, Pricing, Orders | `/v1/checkouts`, `CheckoutStarted` | Implemented vertical slice |
| Guest order tracking | Orders, Next.js local state | `/v1/orders` | Implemented |
| COD | Checkout, Orders, Payments | `COD` payment method | Partial: no dedicated capture workflow |
| Raiffeisen hosted card | Payments | RaiAccept session/webhook/refund | Partial unless credentials and HTTPS URLs are configured |
| Installment requests | Checkout, Orders, Payments | `INSTALLMENT_*` | Partial: state exists, no bank approval workflow |
| View/cancel orders | Orders | `/v1/orders` | Implemented |
| Fulfilment/returns | Fulfilment | `/v1/fulfilments`, `/v1/returns` | Implemented baseline |
| Invoices/PDF | Invoicing | `/v1/invoices*`, `InvoiceIssued` | Implemented as a merchant projection; not fiscal |
| Reviews | Reviews | `/v1/reviews*`, order paid events | Implemented |
| Stock alerts | Inventory, Notifications | `/v1/stock-alerts*`, `EmailRequested` | Implemented |

### Seller

| Feature | Status |
|---|
| Apply to become seller, dashboard, and role membership | Implemented |
| Create/edit listings | Implemented |
| Submit listings for moderation | Implemented |
| Submit listing identities from server-side seller resolution | Implemented |

Seller payouts/settlement are only partial: commission and settlement ledgers exist, but no actual bank payout provider exists.

### Administrator

| Feature | Status |
|---|
| Approve/suspend sellers | Implemented |
| Approve/reject/suspend listings | Implemented |
| List/review fraud cases and allow/deny | Implemented |
| Payment reconciliation/refund route | Implemented at API/provider level |
| Review/moderate reviews | Implemented |
| Return request decisions | Implemented |

### Catalog and marketplace

- Product CRUD/create/edit and seller ownership: **Implemented**.
- Seller-owned listing visibility: **Implemented**.
- Product publishing/removal events: **Implemented**.
- Media URLs: **Implemented storage of up to 12 URLs in models**, but no object-storage upload.
- Real seller onboarding verification: **Partial**.
- Multi-warehouse/catalog variants: **Planned**.

### Inventory

- Stock availability/upsert: **Implemented**.
- Atomic multi-line reservation: **Implemented**.
- 15-minute expiry: **Implemented**.
- Capture confirmation: **Implemented**.
- Stock alerts: **Implemented**.
- Replenishment purchase workflows or warehouse optimization: **Not implemented**.

### Payments

- Payment provider discovery: **Implemented**.
- Pending payment records: **Implemented**.
- Provider capture webhook: **Implemented**.
- Capture idempotency and reference conflict handling: **Implemented**.
- RaiAccept session creation/refund/transaction verification: **Implemented** if provider configured.
- Real COD capture: **Partial**.
- Universal refund provider: **Partial**.
- Payment methods beyond those named: **Not implemented**.

### Fulfilment

- Shipment on order placed: **Implemented**.
- Tracking, status transitions, cancellation: **Implemented**.
- Return request/review: **Implemented**.
- Real carrier label/shipping integration: **Not implemented**.

### Notifications

- Durable email delivery: **Implemented**.
- Retry/lease/dead state: **Implemented**.
- SMTP: **Implemented** when credentials exist.
- Push/SMS/in-app notifications: **Not implemented**.

### Search and recommendations

- PostgreSQL search projection and filters: **Implemented**.
- Typeahead: **Implemented**.
- Frontend heuristic related products and paid-order popularity: **Implemented**.
- ML recommendations: **Not implemented**.
- Search index engine (Elasticsearch/OpenSearch) or Redis cache: **Not implemented**.

### Analytics

- Event capture and paid-order projections: **Implemented**.
- Popular product API: **Implemented**.
- User-facing dashboards: **Partial**.

## 7. Engineering decisions and rationale

### Why Go

The codebase uses Go consistently for independent services. Go is verified by executable behavior and CI. It offers small stateless binaries, straightforward HTTP/Kafka adapters, PostgreSQL support, and predictable concurrency for workers/relay loops. The repository does not document a benchmark or team rationale, so this is a technical trade-off rather than a proven original intent.

### Why microservices

The ADR states independent deployment, domain ownership, and scaling are product constraints. The code implements that trade-off with service-owned databases and events. The cost is stronger operational complexity and eventual consistency. Some responsibilities could be over-separated for an early team, especially minor projection services.

### Why Kafka

Kafka is used for cross-domain facts that should survive failures and not delay the request path:

- catalog publication,
- order/inventory/fraud/payment state,
- fulfilment and invoicing,
- notifications,
- commissions and settlements,
- analytics.

The ADR and code show bounded at-least-once semantics. Kafka is not used for the request's internal correctness: database transactions and HTTP/gRPC handle synchronous command validation.

### Why PostgreSQL

PostgreSQL is the source of truth for every domain. It supports constraints, transactions, row locks, JSON, integer money, and simple migrations. The database-per-service pattern is implemented as one logical database/container per service.

### Redis

Redis is used by the gateway for fixed-window rate limiting. It is not the source of truth.

### Scalability

Stateless HTTP services can scale by replica. Kafka consumer groups distribute events. Database pools are configurable. The Compose broker has one partition and one replica, so it does not demonstrate Kafka throughput or high availability. Catalog/search read projections can scale independently conceptually, but Compose has no Kubernetes rollout for most services.

### Fault tolerance

Implemented:

- database health, liveness/readiness split,
- graceful termination,
- bounded pool and HTTP timeouts,
- outbox retry,
- Kafka reconnect,
- consumer retry/DLQ,
- Redis fail closed for protected gateway scopes,
- inventory reservation expiry,
- idempotency and processed-event inboxes.

Not implemented:

- circuit breakers,
- distributed tracing export,
- a service mesh,
- multi-AZ state,
- warm standby/multi-region,
- dead-letter alert notifications,
- automated compensation jobs for every late/failed state.

### Consistency

The Orders/Inventory/Fraud/Payments workflow is an implemented saga through Kafka. It uses persisted state and monotonic transitions. It has no distributed transaction. `ReservationConfirmed` and `PaymentCaptured` are reconciled to make `OrderPaid` occur once.

### Security

Implemented:

- Argon2id passwords and pepper,
- opaque sessions hashed in PostgreSQL,
- secure-cookie configuration guards,
- OAuth state hashing,
- RBAC roles,
- gateway session introspection,
- browser identity-header stripping,
- idempotency,
- input limits,
- signed RaiAccept provider workflows,
- metrics bearer token,
- loopback-bound local ports.

Missing or partial:

- JWT refresh/access-token rotation is not implemented; the repository uses opaque sessions.
- MFA is absent.
- CSRF defense is partial via mutation Origin checking and cookie-authenticated session writes may need stronger token-based protection.
- CORS is not a principal edge policy in the gateway.
- No secret manager or workload identity.
- No mTLS.
- No data encryption-at-rest implementation (PostgreSQL container volume only).
- Provider webhook authentication implementation should be reviewed per endpoint and provider configuration before production.

### Observability

The repository implements:

- Prometheus metrics and scrape config,
- request count/latency metrics,
- database pool metrics,
- outbox backlog/age,
- DLQ publication counter,
- Kafka exporter,
- structured access logs,
- W3C `traceparent` parsing/generation and propagation,
- liveness/readiness.

Distributed trace export is not implemented. Alert notifications are not configured. Frontend Web Vitals and database/Kafka lag dashboards beyond configured alerts are partial or absent.

## 8. Infrastructure and deployment

### Docker Compose

`docker-compose.yml` defines Kafka, Kafka init/exporter, Redis, all PostgreSQL databases, all Go services, gateway, Prometheus, and Next.js.

It publishes gateway `8080`, web `3000`, and Prometheus `9090` only on loopback. Kafka, databases, Redis, and backend services remain on the Compose network.

Services use shared pool/metrics environment variables and health checks:

- `/livez`: process liveness,
- `/readyz`: database/dependency readiness,
- `/healthz`: compatibility health endpoint.

### Kubernetes

Only `infrastructure/kubernetes/base/gateway.yaml` contains a concrete gateway Deployment/Service with two replicas, resource bounds, and probes. `kustomization.yaml` adds it to a Kustomize base.

`infrastructure/helm/Chart.yaml` defines chart metadata but no templates beyond the Helm identity file. There is no complete Kubernetes deployment for the database or remaining services.

### CI

`.github/workflows/ci.yml` runs:

- Go formatting check,
- `go vet ./...`,
- `go test ./...`,
- Node 26 npm ci,
- frontend tests,
- lint,
- build.

There is no container build/push, SBOM, security/SAST/secret scan, contract compatibility, or CD workflow in the configured CI.

### Configuration

`.env.example` documents database URLs, secrets, payment credentials, OAuth credentials, SMTP, Redis/rate limits, metrics, public URL, and database pool/timeout settings.

Key configuration:

- `POSTGRES_PASSWORD`
- `AUTH_GATEWAY_SECRET`
- `IDENTITY_PASSWORD_PEPPER`
- `PAYMENT_WEBHOOK_SECRET`
- `RAIACCEPT_*`
- `GATEWAY_REDIS_URL` and gateway limits
- `APP_PUBLIC_URL`
- OAuth provider credentials
- `SMTP_*`
- `METRICS_TOKEN`
- `DB_*` pool and statement settings

Production secret management is not implemented.

### Monitoring

`monitoring/prometheus.yml` scrapes gateway/services and Kafka exporter. `monitoring/alerts.yml` includes:

- unavailable services,
- Kafka exporter,
- HTTP 5xx/latency,
- database pool waits,
- Kafka consumer lag,
- outbox stalls,
- DLQ publications.

There are no external notification integrations.

### Run locally

```powershell
Copy-Item .env.example .env
docker compose up --build
```

Open:

- storefront: `http://localhost:3000`
- gateway: `http://localhost:8080`
- Prometheus: `http://localhost:9090`

Checks:

```powershell
go vet ./...
go test ./...
cd web
npm test
npm run lint
npm run build
```

Run seller-to-invoice Compose smoke test:

```powershell
pwsh -File tests/compose-smoke.ps1
```

## 9. Repository structure

```text
contracts/                 Shared event types and topic contracts
platform/
  dbx/                     PostgreSQL pool utilities
  eventbus/                Kafka consumer/publisher/outbox/DLQ/replay
  httpx/                   HTTP server, metrics, correlation, timeouts
  grpcx/                   gRPC helpers
  idempotency/             Idempotency store logic
  ids/                     ID generation
  observability/           Metrics helpers
  pricingrpc/              gRPC pricing client
services/
  gateway/                 Public reverse proxy and auth/rate limiting
  identity/                Accounts, sessions, OAuth, roles
  catalog/                 Product and listing write model
  pricing/                 Price model and quotes
  checkout/                Idempotent checkout boundary
  inventory/               Stock/reservation ledger
  orders/                  Order authority/saga
  payments/                Capture/webhook/refund integration
  fraud/                   Order risk and review
  fulfilment/              Shipments/returns
  invoicing/               Draft/issued invoice/PDF projection
  cart/                    Cart/wishlist aggregate
  search/                  Search projection
  sellers/                 Seller applications and membership
  reviews/                 Reviews and verified purchases
  analytics/               Event/commerce projections
  order-processing/        Saga projection
  commissions/             Seller commission entries
  settlements/             Seller balances/payout batches
  notifications/           Durable SMTP delivery
web/
  app/                     Next.js pages and API route proxies
  app/api/                 Server-side gateway proxies
  public/                  Static assets
  package.json             Frontend scripts/dependencies
apps/ios/                  Partial SwiftUI app
infrastructure/
  kubernetes/base/         Gateway manifest/Kustomize
  helm/                    Helm metadata only
monitoring/                Prometheus config and alerts
.github/workflows/ci.yml   GitHub Actions
tests/                     Compose smoke/performance tests
```

Where to implement:

- Public HTTP route: gateway route map plus relevant service `main.go`.
- Database state: service migration plus service main/repository logic.
- Cross-service fact: add a versioned type in `contracts/events.go`, write outbox in the producer transaction, consume via `platform/eventbus`, update inbox/projection.
- Frontend proxy: `web/app/api/<feature>/route.ts`.
- Frontend behavior: `web/app/`.
- Infrastructure: `docker-compose.yml`, monitoring, and Kubernetes/Helm only if that deployment surface is intended.

## 10. Security, reliability, and scalability

### Authentication and authorization

Identity uses opaque server-side sessions. Password login is Argon2id and verification is token-based. The gateway validates the session and sends trusted downstream headers. Downstream handlers also enforce role checks for administrator, seller, and customer operations. Resource ownership is often enforced by SQL conditions such as `customer_id`/`order_id`.

There is no JWT implementation in the active Identity service.

### RBAC

Roles include `CUSTOMER` and platform/admin roles. The gateway/handlers recognize `ADMIN` and `SUPER_ADMIN` in code. Seller routes require seller membership and the catalog resolves approved sellers server-side.

### Input validation

HTTP handlers validate JSON, lengths, positive quantities, money ranges, status enums, and email/URI shapes. SQL uses parameterization and constraints. Next.js API routes add request-size and basic field validation.

### Idempotency

Checkout, quotes, orders, payment webhooks/captures/refunds, and some cart operations use idempotency/inbox mechanisms. Kafka events use event IDs and `processed_events` deduplication. Provider notification keys deduplicate RaiAccept notifications.

### Idempotency gap

Not every public mutation has the full principal/endpoint/request-hash mechanism. Several handler mutations rely on database constraints or event inbox deduplication. The consistency rules are therefore not uniform across the entire API.

### Rate limiting

Redis fixed-window limits protect auth, OAuth, checkout, search/typeahead. Redis unavailable causes protected requests to fail closed at 503.

### Fault isolation

Kafka decouples optional downstream workflows from checkout, and noncritical analytics/search/notifications do not synchronize with order placement. However, Checkout synchronously depends on Pricing, and the gateway/proxy returns 503 for unavailable downstream services.

### Distributed transactions

No distributed transaction or 2PC. Cross-service consistency is eventual and implemented as an order saga with compensation/failure states.

### Retry and DLQ

Implemented for Kafka consumers and outbox publishing. No HTTP retry circuit breaker is implemented in this repository. Provider calls use bounded context/timeouts in specific flows.

### Horizontal scaling

Services are stateless apart from PostgreSQL/Kafka/Redis. Replication can be added for HTTP services and Kafka consumer groups. PostgreSQL, Kafka, Redis, and object/PDF storage need independent scaling/availability changes before production.

### Single points of failure

In Compose:

- Kafka is a one-node broker.
- PostgreSQL databases are one container each.
- Redis is a single container.
- Gateway is initially one service instance in Compose.
- SMTP and payment providers are external dependencies.
- Kafka init creates one partition for each topic.
- No automatic backup/restore or PITR is configured.

## 11. Developer mental model

### Opening the app

The Next.js layout loads, and catalog pages call the Next.js `/api/products` proxy. It forwards to the gateway, which routes to Catalog. Catalog queries its PostgreSQL `products` table for public published listings. If the live catalog fails or is empty, Next.js may return labelled sample products.

### Browsing products

Public catalog listing comes from Catalog. Search requests go to Search, whose `search_products` table is maintained from Catalog Kafka publication/removal events. Product popularity comes from Analytics, aggregated from paid OrderPaid events. The browser should not treat sample listings or browser cart prices as authoritative.

### Adding to cart

The current browser cart is local storage and uses Web Locks to avoid cross-tab read-modify-write races. It prevents mixed currencies and limits quantities to 99. It does not synchronously reserve stock or write a cart service record in the normal checkout UI. Backend Cart/Wishlist routes exist separately.

### Placing an order

Next.js performs a quote request and checkout request with the same browser-generated UUID Idempotency-Key.

1. Pricing looks up each product's current service-owned price and creates a 15-minute quote.
2. Checkout obtains/consumes that quote, validates contact/delivery/payment, creates the checkout row, and writes `CheckoutStarted` to its outbox transactionally.
3. Checkout returns `202` and a checkout ID.
4. Orders consumes `CheckoutStarted`, creates an order in `PENDING_INVENTORY`, and publishes `OrderPlaced`.
5. Inventory reserves all order lines atomically or emits `ReservationFailed`.
6. Fraud consumes `OrderPlaced`, records an assessment, and emits allow/review/deny.
7. Orders reconciles inventory and fraud. It requests payment only after both gates permit it.

### Source of truth

| Data | Source of truth |
|---|---|
| Account/session/password | Identity PostgreSQL |
| Product/listing/status | Catalog PostgreSQL |
| Published price | Pricing PostgreSQL projection; original publication is Catalog event |
| Quote | Pricing PostgreSQL |
| Checkout boundary | Checkout PostgreSQL |
| Order state/total/immutable lines | Orders PostgreSQL |
| Stock/reservations | Inventory PostgreSQL |
| Payment attempt/capture/refund | Payments PostgreSQL |
| Fraud decision | Fraud PostgreSQL |
| Shipment/return | Fulfilment PostgreSQL |
| Search index | Search PostgreSQL projection |
| Invoice/PDF | Invoicing PostgreSQL |
| Seller/commission/balance | respective service PostgreSQL |
| Cart UI convenience | Browser local storage |
| Account wishlist | Cart PostgreSQL through its API |

### Paying

For Raiffeisen, Orders publishes `PaymentRequested`. Payments consumes it and creates a pending payment. It creates a hosted RaiAccept session and returns a redirect URL. The provider posts a signed webhook. Payments validates/deduplicates it, stores the provider notification, updates `payments.status=CAPTURED`, and publishes `PaymentCaptured`.

Inventory confirms each order reservation and emits `ReservationConfirmed`. Orders also consumes `PaymentCaptured`. Only after it has captured payment and inventory confirmation can it set `status=PAID` and publish `OrderPaid`.

For COD, no external capture event is implemented in the repository. The full COD to paid state transition is therefore not complete.

### Fulfilment and invoice

`Fulfilment` creates `AWAITING_PAYMENT` shipment work on `OrderPlaced`. `OrderPaid` changes it to `READY`. Status updates can move it through dispatch, transit, delivered, or cancellation.

Invoicing creates a DRAFT invoice on `OrderPlaced`, then after `OrderPaid` generates a PDF, stores it in PostgreSQL, marks it ISSUED, emits `InvoiceIssued`, and queues a notification email.

### Commission and settlement

`Commissions` consumes `OrderPaid` and creates commission entries. `Settlements` consumes CommissionCalculated and updates seller balances/ledger entries. Payout batch creation is available, but no actual payout rail is implemented.

### End-to-end example

A customer adds a EUR product to the browser cart, submits checkout with COD:

1. Next.js sends `/api/checkout` a valid UUID Idempotency-Key and cart lines.
2. Next.js calls `/v1/quotes`; the Gateway applies guest identity and Pricing creates a quote.
3. Next.js calls `/v1/checkouts`; Checkout verifies the quote and commits `checkouts` plus `CheckoutStarted`.
4. Orders creates a PENDING_INVENTORY order and publishes `OrderPlaced`.
5. Inventory atomically reserves all line quantities or fails.
6. Fraud calculates velocity/item count and publishes an allow/review/deny decision.
7. Orders only creates `PaymentRequested` once inventory is reserved and fraud allows.
8. Payments consumes the request and records pending COD payment.
9. Fulfilment creates AWAITING_PAYMENT shipment work.
10. No implemented COD capture event advances this to paid in the repository. With Raiffeisen, provider capture reconciles the reservation and Orders emits `OrderPaid`.
11. `OrderPaid` advances fulfilment to READY and issues an invoice.
12. Inventory confirms stock, notifications send email if configured, analytics records events, and reviews become eligible only after paid status.

## 12. Technical assessment

### Well-designed areas

- Strong domain separation and database ownership are applied consistently.
- Transactional outbox and processed-event idempotency are present throughout.
- Orders and Payments reconcile capture rather than treating a provider call as order authority.
- Inventory uses a 15-minute hold and whole-order atomic reservation.
- Public quote and order IDs are distinct from browser/cart state.
- Contact/delivery/order-line snapshots preserve immutable commerce context.
- Health, metrics, logging, correlation, and alert scaffolding are mature for a local vertical slice.
- Seller and catalog moderation is wired through server-side authorization.

### Effective engineering patterns

- Keyed Kafka events preserve per-order/aggregate ordering.
- Database constraints back status and money invariants.
- Idempotency records replay exact stored responses.
- `PROCESSED_EVENTS` inboxes make retried Kafka effects safe.
- Gateway session resolution centralizes browser identity.
- Search and analytics are projections that do not gate checkout.
- Graceful shutdown and Redis fail-close behavior reduce silent failure.

### Biggest weaknesses

1. **COD paid-state workflow is incomplete.** The payment and fulfilment logic does not define a clear COD capture/collection event, so its claimed end-to-end completion is uncertain.
2. **Production database infrastructure is absent.** Compose databases have no backups/PITR, TLS, replication, migration promotion, or production secret management.
3. **Security hardening is incomplete.** No CSRF token, MFA, mTLS, secret manager, KMS, workload identity, or universal webhook threat model is visible.
4. **Distributed tracing export and log aggregation are missing.** Traceparent is implemented, but no centralized backend is configured.
5. **Cross-service availability is not fully isolated.** Checkout synchronously depends on Pricing and the gateway on every routed service. There are no circuit breakers or bulkheads.
6. **The Kafka stack is not production-shaped.** One node/one partition/one replica, no ACLs/quotas, and no managed broker configuration.
7. **Outbox/DLQ operational tooling is partial.** Replay exists, but no automated recovery, retention, operator UI, or alert routing exists.
8. **Object storage is missing.** Product image URLs and invoice PDF blobs live as external URLs/database bytes rather than a documented storage/CDN lifecycle.
9. **Some ADR roadmap items are not implemented.** Terraform, tracing, production DR, managed infrastructure, production Kubernetes, and secure external alerting are absent.
10. **Installment and refund workflows are provider-specific/partial.** UI and state names exist, but approvals, settlement, and refund completeness vary by provider.

### Potential overengineering

- Splitting projection-only domains such as analytics and order-processing into independent services can add Kafka and operational cost before scale justifies it.
- A 20-service Compose stack amplifies local debugging and resource use, though it provides excellent architecture isolation.
- The shared monorepo and dozens of migration/outbox implementations impose a fixed reliability burden on every feature.

### Highest-priority production improvements

1. Complete COD capture and paid-state semantics, or explicitly model COD as an unpaid fulfilment state.
2. Add provider-specific webhook test vectors and reconcile signed provider references in staging.
3. Implement CSRF/MFA/secret-manager/KMS/mTLS policy appropriate to deployment.
4. Complete production Compose/Kubernetes: all service deployments, databases, Kafka/Redis topology, backups, TLS, secrets, HPA/PDB.
5. Add end-to-end checkout, payment, refund, inventory-expiry, and DLQ replay tests.
6. Add OpenTelemetry trace/export and centralized logs with redaction.
7. Add HTTP retry/circuit-breaker policy and explicit bulkheads around Pricing/Identity/provider calls.
8. Add database migration promotion and expand/contract compatibility tests.
9. Complete COD, installment bank approval, real carrier, and object-storage integrations or mark them clearly preview.
10. Remove or clearly label sample catalog content and verify that no non-purchasable preview reaches checkout.

### Before contributing

- Use `Catalog` for listing state, `Pricing` for authoritative quotes, `Orders` for order authority, `Inventory` for stock, `Payments` for provider state, and `Fulfilment`/`Invoicing` for downstream projections.
- Never query another service's database.
- Put state and integration events in the same transaction.
- Use Kafka keys for aggregate IDs and event IDs for inbox deduplication.
- Keep event payloads additive and versioned.
- Return the stored Idempotency-Key response instead of executing a mutation twice.
- Preserve the distinction between `PaymentCaptured`, inventory confirmation, and `OrderPaid`.
- Treat Next.js sample products and browser cart state as presentation convenience, not source of truth.
- Update `contracts/` and topic documentation when a public integration event changes.
