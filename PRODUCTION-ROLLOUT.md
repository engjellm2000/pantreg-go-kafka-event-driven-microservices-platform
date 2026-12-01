# ShopClass production rollout

The repository has a strong event-driven starting point, but the storefront is
not production-ready until the following capabilities are connected and tested.
This is deliberately explicit: a polished checkout UI is not a live payment or
an authenticated order.

## Customer journey

1. **Identity** — add an `identity` service (OIDC/OAuth 2.1 provider or a
   managed equivalent), email verification, password-reset, MFA for sensitive
   changes, short-lived access tokens and rotating refresh tokens in secure,
   HttpOnly cookies. The gateway must derive `customerId` from the session;
   never accept it from the browser request body.

   The repository now includes a first-party identity service using Argon2id,
   opaque server-stored session tokens and HttpOnly cookies. It is a practical
   foundation, not a replacement for the operational controls above: production
   must disable development token exposure, enforce HTTPS cookies and connect
   verification delivery to a transactional email provider.
2. **Cart and pricing** — keep the existing cart and quote services as the
   source of truth. Create an expiring quote from the cart before checkout;
   only the quote, never browser totals, may create an order.
3. **Checkout** — collect address and delivery method, validate server-side,
   call checkout with an idempotency key, then create either a COD commitment
   or a provider-hosted payment session. Do not collect PAN, CVV, bank
   credentials or payment tokens in ShopClass forms.
4. **Order lifecycle** — snapshot merchant, address, product and price on each
   order line. Use an explicit state machine, for example:
   `PENDING_INVENTORY → AWAITING_PAYMENT/COD_CONFIRMED → PAID → PROCESSING →
   SHIPPED → DELIVERED`; terminal paths are `CANCELLED`, `PAYMENT_FAILED` and
   `REFUNDED`.
5. **After purchase** — send transactional emails from the order event stream:
   confirmation, payment result, dispatch/tracking, delivery, cancellation,
   return approval and refund. Store delivery attempts and provider message IDs
   to make email publishing idempotent.

   The invoicing service creates a customer-visible `DRAFT` snapshot from each
   placed order and issues a numbered, immutable PDF after confirmed payment.
   It must not be presented as a Kosovo fiscal/tax invoice until fiscalization,
   tax, and payment/fulfilment policy are approved.

The repository now publishes email-verification requests through the identity
service's transactional outbox to `commerce.notifications.v1`. The notification
consumer deduplicates and persists those requests as `QUEUED`. Before claiming
that emails are live, configure SMTP or replace the adapter with a
transactional-email provider. The included SMTP worker leases work before
delivery, requires STARTTLS by default, records status/error details, and
retries with bounded backoff. Add provider message IDs and delivery-event
webhooks when the final provider is selected.

## Cancellation, returns and support

Cancellation must be a server-side policy check, not a button-only decision.
Allow customer self-cancellation only while no fulfilment handoff has happened
(usually `PENDING_INVENTORY`, `AWAITING_PAYMENT`, `COD_CONFIRMED` or
`PROCESSING`, depending on the merchant SLA). Once shipment has been created,
open a support case instead. ShopClass now accepts a customer-owned, order-level
return request only after delivery. Customers can inspect their request history;
administrators can approve or reject requests, with the decision timestamp,
review note and administrator ID retained for audit. The current first iteration
does not identify individual order lines, collect evidence, enforce a statutory
return window or initiate a refund. Define those policies before production
launch. Return approval and refund are separate operations: refunds must be
initiated through the original payment provider and reconciled via signed
webhooks; never treat a browser redirect as payment confirmation.

The customer endpoints are `GET/POST /v1/returns`; administrators use
`GET /v1/admin/returns` and `PATCH /v1/admin/returns/{id}`. The workflow is
persisted with Fulfilment, which verifies that the authenticated customer owns
the delivered order before accepting the request. An active request prevents
duplicates; a rejected request can be resubmitted.

The order service now has this policy boundary: it permits cancellation only in
`PENDING_INVENTORY` and `PENDING_PAYMENT`, records the transition and emits an
`OrderCancelled` outbox event. Inventory consumes that event to release an
active reservation in the same database transaction. The public gateway strips
the customer identity header until real authentication is installed, so this
endpoint cannot be impersonated before the identity rollout.

Customer-owned order, quote and checkout APIs now require the customer identity
resolved from the authenticated gateway session and reject a mismatched request
body. Internal quote calls forward that same trusted identity. This prevents a
logged-in user from reading or initiating commerce work for another customer.

## Kosovo payment rollout

Offer COD from day one, with fraud/abuse controls (phone verification, order
limits, velocity checks and merchant-specific confirmation rules). For cards,
start the commercial onboarding with **Raiffeisen Kosovo**: its current
E-Commerce offering describes a merchant application, site review and contract
before accepting payments, with a merchant portal, 3-D Secure/PCI-DSS claims,
refund support and hosted integrations. ShopClass now implements RaiAccept's
two-step hosted checkout using the API contract exposed by Raiffeisen's
published WooCommerce integration: authenticate, create an order, create a
hosted checkout session, and verify notifications by querying the authenticated
transaction API.
[Raiffeisen Kosovo E-Commerce](https://www.raiffeisen-kosovo.com/en/business/pranimi-i-pagesave/raiffeisen-e-commerce.html)
links to the [RaiAccept documentation](https://docs.raiaccept.com/shop-plugins.html)
and the [published payment plugin](https://wordpress.org/plugins/raiffeisen-payment-gateway/).

Before enabling cards, complete the bank's merchant application, website review
and contract, then configure the sandbox API username/password and public HTTPS
URLs in the secret store: `RAIACCEPT_USERNAME`, `RAIACCEPT_PASSWORD`,
`RAIACCEPT_RETURN_URL`, and `RAIACCEPT_NOTIFICATION_URL` (the latter must reach
`/v1/provider-webhooks/raiaccept` on the public gateway). Replace sandbox
credentials with production credentials only after a successful sandbox
purchase and bank review. The current adapter accepts EUR only. Missing or
incomplete settings leave the card option disabled; credentials alone do not
prove merchant activation.

The RaiAccept notification body is not trusted as payment evidence. ShopClass
uses its order and transaction identifiers only to fetch the authenticated
transaction status, then checks the merchant reference, purchase type, amount
and currency before publishing `PaymentCaptured`. Before creating an order or
hosted session, ShopClass persists an in-flight state; if the provider outcome
cannot be safely determined, the operation stays blocked for merchant
reconciliation instead of being retried in a way that could create duplicate
orders or sessions. Administrators can inspect unresolved payments through
`GET /v1/admin/payments/reconciliation`; it excludes personal data and lists
ambiguous operations immediately, plus in-flight operations older than five
minutes. The endpoint is read-only: confirm the result in RaiAccept Merchant
Center before taking any manual action. RaiAccept refunds are exposed only
through the admin-only `POST /v1/admin/payments/{orderId}/refund` endpoint,
require an idempotency key, and support full or partial verified refunds. Live
refund behavior still requires sandbox verification and reconciliation before
customer-facing return/refund automation.

Keep BPB behind the same provider interface until BPB supplies current merchant
API and certification material in writing. The public BPB page found during
initial research documents cardholder support, not a merchant gateway contract,
so it is not sufficient to implement against. [BPB customer service](https://bpbbank.com/en/banka/customer-service/)

Suggested provider boundary:

```text
CreatePayment(order, returnURL) -> hosted redirect URL | provider reference
VerifyWebhook(raw request)      -> verified payment event
Refund(provider reference, sum) -> refund reference
```

Each adapter uses a strict timeout and retries only safe calls. Save provider
references; redact headers, payment payloads and PII from logs.

## Reliability and scale gates

- Keep PostgreSQL per service, transactional outbox, Kafka consumer inbox and
  per-topic aggregate-key publication ordering. Downstream fulfilment and
  invoicing must consume the Orders-authorized `OrderPaid`, not raw
  `PaymentCaptured`.
- Treat checkout as a saga, not a cross-database ACID transaction. Inventory
  expiry releases every active reservation for an order in one transaction;
  Orders emits `OrderPaid` only after it has both a captured payment and a
  confirmed whole-order reservation. A late capture moves the order to
  `REFUND_REQUESTED` and the payment to `REFUND_REQUIRED` for administrator
  reconciliation. Verify the provider transaction and issue any refund through
  the explicit, idempotent admin workflow; do not silently automate bank refunds.
- Monitor the payment reconciliation queue and replay/DLQ operations. Test
  duplicate events, late captures, reservation expiry, and out-of-order event
  delivery against the production Kafka and PostgreSQL topology before launch.
- Add database indexes for customer order history `(customer_id, created_at
  DESC)`, order status work queues `(status, updated_at)`, and payment/provider
  reference lookups. Inspect real query plans before adding indexes.
- Cache public catalog/category reads at the edge; paginate catalog and order
  history with cursor pagination. Catalog, order, invoice, and return histories
  now expose backward-compatible keyset cursors; search and account surfaces
  should adopt them where large result sets require incremental loading. Do not
  cache account/order responses in a shared cache.
- Apply gateway rate limits by authenticated customer and IP; use a WAF, CSRF
  protection for cookie-authenticated mutations, CSP, secret management,
  encrypted backups, audit logs and alerting.
- Load test the actual checkout/write path, failure-test duplicate webhooks and
  broker redelivery, and maintain SLOs for checkout acceptance, payment
  reconciliation and email delivery before launch.

## Current UI limitation

The `/checkout` route supports both authenticated customers and guests. It
creates an authoritative quote and starts an idempotent checkout; the gateway
derives a scoped opaque guest identity from a validated idempotency key. The
confirmation reference is the checkout ID while the asynchronous workflow
creates the eventual order. Guests can track the resulting order through the
browser-persisted tracking key and `/orders/track`; account customers retain
order, invoice, fulfilment, and return access. Contact and delivery details are
validated server-side and snapshotted onto the checkout and resulting order.

If RaiAccept is configured, the card flow waits for inventory reservation
before creating a hosted session; card data never enters ShopClass. The bank's
sandbox and production merchant accounts, site approval, endpoint reachability,
settlement settings, and refund/reconciliation operations remain deployment
responsibilities.
