# Launch readiness, round 1: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pantreg can take real shoppers and sellers: staff run the marketplace from a role-based admin console with an activity log, refunds and payouts can be paid from bank details held in the system, the legal and help pages exist, two storefront security gaps are closed, and search shows current shop names.

**Architecture:** Each Go service gains the admin endpoints it owns and checks one shared permission table (`platform/staff`). Every staff change writes an `AdminActionRecorded` event to the service's own outbox in the same transaction. Analytics projects those events into a permanent table. The Next.js storefront gets an `/admin` layout with one screen per job, six legal and help pages, and the storefront-side forms for IBANs and seller terms.

**Tech Stack:** Go 1.27, PostgreSQL 17 (pgx v5), Kafka 4.4, Next.js 16.4 App Router, React 19.3, TypeScript 6, CSS Modules, `node --test`.

**Spec:** `docs/superpowers/specs/2026-12-11-launch-readiness-design.md`

## Global Constraints

- Database per service, transactional outbox (`INSERT INTO outbox(id,topic,event_key,payload,occurred_at)`), idempotent consumers with `processed_events`, Kafka key = aggregate ID.
- One role per request, the person's highest: SUPER_ADMIN > ADMIN > FINANCE_AGENT > SUPPORT_AGENT > WAREHOUSE_AGENT.
- Services enforce permissions themselves; the console only hides what a role cannot use.
- No IBAN, phone or email in logs. Full IBANs only in responses to roles with `refunds.manage`, `payouts.manage` or `sellers.read` (admin side), or to the owning shop (masked).
- Albanian-first copy; plain CSS Modules with `web/app/tokens.css`; components from `web/components/ui/`; no new UI library.
- Every new Go rule has a unit test; DB behaviour has a `//go:build integration` test using `platform/testdb`; storefront logic has a `.test.mts` file listed in `web/package.json` "test".
- Any new topic, route or setting is added to Compose, `infrastructure/kubernetes/generate.py` (then regenerated), CI and `contracts/TOPICS.md`.
- Migrations are new numbered files (the runner records each file once).
- Commits only when the owner asks (house rule). Each task ends with its checks passing.
- Seller managers do not exist in the sellers service; "owner and manager" in the spec means the owner.

## Review Focus

1. Storefront behind the GKE load balancer: the request URL's host is internal, but a same-site POST must still pass the cross-site check. Expect: allowed when `Origin` equals `APP_PUBLIC_URL`'s origin or the forwarded host. (Task 1 test `allows the public origin behind a proxy`.)
2. A staff member without two-factor sign-in opens `/admin`: expect a clear "set up two-factor sign-in" page, not a console full of 403s. (Task 13 test `mfa staff are sent to enrol`.)
3. Double click on "Krijo pagesën" or "Shëno si të paguar": expect one payout and one PAID transition, the second click answered with the same payout or a 409 the UI explains. (Task 11 tests.)
4. An IBAN typed with spaces and lower case (`xk05 1212 0123 4567 8906`): expect it accepted and stored as `XK051212012345678906`. (Task 6 test `accepts spaced lower-case input`.)
5. A cash-order return that is rejected: its IBAN must still be cleared after 90 days, not kept forever. (Task 8 test `TestRefundAccountsClearedAfter90Days` covers RECEIVED and REJECTED.)

---

## Part A: Security

### Task 1: Refuse cross-site writes

**Files:**
- Create: `web/app/cross-site.ts`, `web/app/cross-site.test.mts`
- Modify: `web/proxy.ts`, `web/package.json` (test list)

**Interfaces:**
- Produces: `isCrossSiteWrite(method: string, headers: Headers, requestUrl: string, publicUrl: string | undefined): boolean`

- [ ] **Step 1: Write the failing tests** in `cross-site.test.mts`:
  - `allows safe methods`: GET/HEAD/OPTIONS with `Origin: https://evil.example` → false.
  - `allows same-origin fetch metadata`: POST with `Sec-Fetch-Site: same-origin` → false; `none` → false.
  - `refuses cross-site fetch metadata`: POST with `Sec-Fetch-Site: cross-site` → true; `same-site` → true.
  - `allows the public origin behind a proxy`: POST, `Origin: https://pantreg.com`, requestUrl `http://10.0.0.5:3000/api/cart`, publicUrl `https://pantreg.com` → false.
  - `allows the forwarded host`: POST, `Origin: https://shop.test`, `x-forwarded-host: shop.test`, `x-forwarded-proto: https`, publicUrl undefined → false.
  - `refuses a foreign origin`: POST, `Origin: https://evil.example`, publicUrl `https://pantreg.com` → true; `Origin: null` → true.
  - `allows non-browser requests`: POST with neither header → false.
- [ ] **Step 2:** `cd web && node --test app/cross-site.test.mts` → FAIL (module missing).
- [ ] **Step 3: Implement** `isCrossSiteWrite`. `Sec-Fetch-Site` decides when present; otherwise compare `Origin` against the set {origin of `publicUrl`, `${x-forwarded-proto ?? url protocol}://${x-forwarded-host ?? host}`, origin of `requestUrl`}. In `proxy()`, before the correlation block and only for `/api/` paths: if `isCrossSiteWrite(request.method, request.headers, request.url, process.env.APP_PUBLIC_URL)` return `NextResponse.json({ error: "Kërkesa u refuzua." }, { status: 403 })`.
- [ ] **Step 4:** tests pass; add the file to the `test` script.

### Task 2: Guest checkout details not kept by default

**Files:** Modify `web/app/checkout/checkout-form.tsx:103` and the restore effect at `:154`.

- [ ] **Step 1:** Change the initial state to `useState(false)`; in the restore effect, when `readCheckoutProfile()` returns a profile, call `setRememberDetails(true)`.
- [ ] **Step 2: Verify in the browser** (web-dev preview): fresh guest checkout shows the box unticked; tick it, place an order, reload checkout: details prefilled and box ticked. Signed-in checkout unchanged.

### Task 3: Staff permission table and two-factor sign-in for all staff

**Files:**
- Create: `platform/staff/staff.go`, `platform/staff/staff_test.go`, `web/app/admin/staff-permissions.json`
- Modify: `services/identity/cmd/identity/main.go:419,832`, `services/identity/cmd/identity/account.go:582`, identity tests

**Interfaces:**
- Produces (Go, package `staff`):
  - `type Permission string` with constants `Overview="overview"`, `OrdersRead="orders.read"`, `FraudDecide="fraud.decide"`, `ShipmentsRead="shipments.read"`, `ShipmentsMove="shipments.move"`, `ReturnsRead="returns.read"`, `ReturnsReview="returns.review"`, `ReturnsReceive="returns.receive"`, `RefundsManage="refunds.manage"`, `PayoutsManage="payouts.manage"`, `SellersRead="sellers.read"`, `SellersModerate="sellers.moderate"`, `CatalogModerate="catalog.moderate"`, `ReviewsModerate="reviews.moderate"`, `StaffManage="staff.manage"`, `AuditRead="audit.read"`.
  - `func Allowed(role string, p Permission) bool`
  - `func IsStaff(role string) bool`
  - `func Require(w http.ResponseWriter, r *http.Request, p Permission) bool`: on refusal writes 403 `{"error":"your role cannot do this"}`.
  - `func Table() map[string][]Permission` (for the parity test)
- Produces (web): `staff-permissions.json` = `{ "<ROLE>": ["<permission>", ...] }`, same content as `Table()`.

Table (SA = SUPER_ADMIN, A = ADMIN, SUP = SUPPORT_AGENT, FIN = FINANCE_AGENT, WH = WAREHOUSE_AGENT):

| Permission | Roles |
|---|---|
| overview | SA A SUP FIN WH |
| orders.read | SA A SUP FIN |
| fraud.decide | SA A |
| shipments.read | SA A SUP WH |
| shipments.move | SA A WH |
| returns.read | SA A SUP FIN WH |
| returns.review | SA A SUP |
| returns.receive | SA A SUP WH |
| refunds.manage | SA A FIN |
| payouts.manage | SA A FIN |
| sellers.read | SA A FIN |
| sellers.moderate | SA A |
| catalog.moderate | SA A |
| reviews.moderate | SA A SUP |
| staff.manage | SA A |
| audit.read | SA A |

- [ ] **Step 1: Write failing tests:** `TestAllowedMatchesSpec` (table-driven over every cell above, including CUSTOMER, SELLER and "" → false everywhere); `TestIsStaff` (five roles true; CUSTOMER, SELLER, "" false); `TestRequireWrites403`; `TestStorefrontMirrorMatches` reads `../../web/app/admin/staff-permissions.json` and compares with `Table()`.
- [ ] **Step 2:** `go test ./platform/staff/` → FAIL.
- [ ] **Step 3:** Implement; write the JSON mirror.
- [ ] **Step 4:** In identity, `/me` `mfaRequired` and introspect's downgrade use `staff.IsStaff(role)` instead of `httpx.IsPlatformAdmin(role)`; `adminFindUser` uses `staff.Require(..., staff.StaffManage)`. Add identity unit tests: introspect returns CUSTOMER for a FINANCE_AGENT without TOTP when `IDENTITY_REQUIRE_ADMIN_MFA=true`, and FINANCE_AGENT when enrolled (integration test file, follow the existing introspect tests).
- [ ] **Step 5:** `go test ./platform/staff/ ./services/identity/...` and `go test -tags integration ./services/identity/...` pass.

## Part B: Activity log and backend APIs

### Task 4: Event contracts, audit helper and topic

**Files:**
- Modify: `contracts/events.go`, `contracts/events_test.go`, `contracts/TOPICS.md`, `docker-compose.yml` (kafka-init), `infrastructure/kubernetes/generate.py` (TOPICS) and regenerated `infrastructure/kubernetes/base/**`
- Create: `platform/audit/audit.go`, `platform/audit/audit_test.go`

**Interfaces:**
- Produces (contracts):
  - `AdminActionRecorded = "commerce.audit.v1.AdminActionRecorded"`; `type AdminActionData struct { ActorID, ActorRole, ActorEmail, Action, TargetType, TargetID, Note string }` (json: `actorId, actorRole, actorEmail,omitempty, action, targetType, targetId, note,omitempty`).
  - `SellerReinstated = "marketplace.sellers.v1.SellerReinstated"` (data `SellerData`).
  - `SellerPayoutAccountChanged = "marketplace.sellers.v1.SellerPayoutAccountChanged"`; `type SellerPayoutAccountData struct { SellerID, StoreName, ContactEmail, IBANLast4 string }` (json `sellerId, storeName, contactEmail, ibanLast4`).
  - `SettlementUpdated = "commerce.settlements.v1.SettlementUpdated"`; `SettlementData` gains optional `BankReference string json:"bankReference,omitempty"` and `Note string json:"note,omitempty"`.
- Produces (`platform/audit`):
  - `const Topic = "commerce.audit.v1"`
  - `func Record(ctx context.Context, tx pgx.Tx, r *http.Request, producer, action, targetType, targetID, note string) error`: actor from `X-Customer-ID`, `X-Principal-Role`, `X-Customer-Email`; event key = targetID; note trimmed to 500 runes.
  - `func Event(r *http.Request, producer, action, targetType, targetID, note string, now time.Time) contracts.Event[contracts.AdminActionData]` (pure, for tests).
- Action names used by later tasks: `seller.approve`, `seller.suspend`, `seller.reinstate`, `listing.approve`, `listing.reject`, `listing.suspend`, `homepage.publish`, `review.moderate`, `fraud.allow`, `fraud.deny`, `refund.card`, `refund.manual`, `return.approve`, `return.reject`, `return.receive`, `shipment.move`, `payout.create`, `payout.paid`, `payout.cancel`, `coupon.create`, `coupon.deactivate`, `role.grant`, `role.revoke`. Target types: `seller`, `listing`, `homepage`, `review`, `order`, `return`, `shipment`, `payout`, `coupon`, `user`.

- [ ] **Step 1: Failing tests:** `TestEventTakesActorFromVerifiedHeaders` (ID, role, email from headers; type `AdminActionRecorded`; key = target ID); `TestEventTrimsLongNotes` (600-rune note → 500 runes); contracts round-trip test for `AdminActionData`.
- [ ] **Step 2:** `go test ./platform/audit/ ./contracts/` → FAIL.
- [ ] **Step 3:** Implement. Add `commerce.audit.v1` with retention 31536000000 (365 days) to Compose `create_topic` list, `generate.py` TOPICS, and a TOPICS.md row (`commerce.audit.v1 | sellers, catalog, reviews, fraud, payments, fulfilment, settlements, pricing, identity | analytics | target ID | 365 days`). Update the sellers and settlements rows' event notes where the table lists consumers (`marketplace.sellers.v1` consumers: catalog, notifications).
- [ ] **Step 4:** `python infrastructure/kubernetes/generate.py`; `git diff --stat infrastructure/kubernetes/base` shows only the topic change; tests pass.

### Task 5: Activity log projection, API and gateway routes

**Files:**
- Create: `services/analytics/cmd/analytics/migrations/004_admin_actions.sql`, `services/analytics/cmd/analytics/admin_actions.go`, `services/analytics/cmd/analytics/admin_actions_integration_test.go`
- Modify: `services/analytics/cmd/analytics/main.go` (start consumer, route), `services/gateway/cmd/gateway/main.go` (routes, `emailRoutes`), gateway tests

**Interfaces:**
- Produces: `GET /v1/admin/audit?actor=&action=&targetType=&targetId=&cursor=` (permission `audit.read`) → `{ "items": [{ "id", "occurredAt", "actorId", "actorRole", "actorEmail", "action", "targetType", "targetId", "note" }], "nextCursor": "" }`, newest first, 50 per page, keyset on `(occurred_at, event_id)`. `actor` matches actor ID or email (case-insensitive).
- Table `admin_actions(event_id PK, occurred_at, actor_id, actor_role, actor_email, action, target_type, target_id, note, received_at)`; never purged.
- Consumer group `analytics-admin-actions-v1` on `commerce.audit.v1`; `INSERT ... ON CONFLICT (event_id) DO NOTHING`.
- Gateway: routes `{"/v1/admin/orders","http://orders:8083"}`, `{"/v1/admin/payouts","http://settlements:8098"}`, `{"/v1/admin/audit","http://analytics:8087"}`; `emailRoutes` gains `"/v1/admin"`.

- [ ] **Step 1: Failing tests:** integration `TestAdminActionProjectionIsIdempotent` (same event twice → one row); `TestAuditListFiltersAndPages` (filters by actor email, action, target; 55 rows → 50 + cursor → 5); `TestAdminActionsSurvivePurge` (row 400 days old survives `prunePurchaseData`'s queries); unit `TestAuditRequiresPermission` (SUPPORT_AGENT → 403, ADMIN → 200 shape). Gateway: `TestAdminRoutesReceiveStaffEmail` (`/v1/admin/payouts/x/paid` gets `X-Customer-Email`; `/v1/orders` does not) and route-table test for the three new prefixes.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** Implement. Check how the gateway puts the email into the signed principal (it must reach services through `principal.Protect`).
- [ ] **Step 4:** `go test ./services/analytics/... ./services/gateway/...` and `-tags integration` pass.

### Task 6: IBAN validation

**Files:** Create `platform/iban/iban.go`, `platform/iban/iban_test.go`, `web/app/iban.ts`, `web/app/iban.test.mts`; modify `web/package.json`.

**Interfaces:**
- Go: `func Normalize(raw string) string` (remove spaces, upper-case); `func Valid(raw string) bool` (normalizes, checks country length table and mod-97); `func Last4(normalized string) string`; `func Mask(normalized string) string` → `"XK05 •••• •••• •••• 8906"`.
- TS: `normalizeIban(raw: string): string`, `isValidIban(raw: string): boolean`, `maskIban(normalized: string): string`, same rules.
- Country lengths: every country in the SWIFT IBAN registry; at least XK 20, AL 28, MK 19, ME 22, RS 22, DE 22, AT 20, CH 21, IT 27, FR 27, NL 18, BE 16, SE 24, NO 15, GB 22, TR 26, GR 27, SI 19, HR 21.

- [ ] **Step 1: Failing tests (both languages):** valid `XK051212012345678906`, `AL47212110090000000235698741`, `DE89370400440532013000`; `accepts spaced lower-case input` (`xk05 1212 0123 4567 8906`); invalid checksum `XK051212012345678907`; wrong length `XK05121201234567890`; unknown country `ZZ051212012345678906`; letters in the wrong place; empty. `Mask` and `Last4` of the Kosovo example.
- [ ] **Step 2:** run → FAIL. **Step 3:** implement (mod-97 over the rearranged string in chunks, no big integers). **Step 4:** pass.

### Task 7: Orders admin API

**Files:**
- Create: `services/orders/cmd/orders/admin.go`, `services/orders/cmd/orders/admin_test.go`, `services/orders/cmd/orders/admin_integration_test.go`, `services/orders/cmd/orders/migrations/006_admin_search.sql`
- Modify: `services/orders/cmd/orders/main.go` (routes)

**Interfaces:**
- `func classifyOrderQuery(q string) (kind, value string, ok bool)`: trims, drops a leading `#`; 32 hex → `("id", lower)`; 8 hex → `("prefix", lower)`; contains `@` → `("email", lower)`; at least 8 digits after removing spaces, `+`, `-`, `(`, `)` → `("phone", last 8 digits)`; empty → `("", "", true)` (no filter); anything else → `ok=false` (400 `search by order number, email or phone`).
- `GET /v1/admin/orders?q=&status=&cursor=` (`orders.read`) → `{ "items": [adminOrderSummary], "nextCursor": "" }`, 50 per page, newest first. `adminOrderSummary`: `id, status, paymentMethod, fraudDecision, totalMinor, currency, createdAt, contactName, contactEmail, contactPhone, deliveryCity, itemCount`.
- `GET /v1/admin/orders/{id}` (`orders.read`) → `order` fields plus `contact {name,email,phone}`, `delivery {address,city,postalCode,note}`, `fraudDecision`, `capturedProviderReference`, `updatedAt`, lines with `merchantId`.
- `GET /v1/admin/orders/summary` (`orders.read`) → `{ "byStatus": {"PAID": n, ...}, "today": {"count", "totalMinor", "paidCount"}, "last7Days": {...}, "currency": "EUR" }`. Days are Europe/Belgrade calendar days; FAILED and CANCELLED excluded from today/last7Days; paid = status `PAID`.
- Migration: `orders(id text_pattern_ops)`, `lower(contact_email)`, `right(regexp_replace(contact_phone,'\D','','g'),8)` indexes.

- [ ] **Step 1: Failing tests:** unit `TestClassifyOrderQuery` (`#ABCD1234`, `abcd1234`, full ID, `Ana@Example.com`, `+383 44 123 456`, `044-123-456` → same 8 digits `44123456`, `hello` → not ok); `TestAdminOrdersRequirePermission` (WAREHOUSE_AGENT, CUSTOMER → 403). Integration `TestAdminOrderSearch` (finds by prefix, email any case, phone with +383 and 0 prefix, status filter, cursor paging); `TestAdminOrderSummary` (cancelled excluded, paid count).
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** unit + integration pass.

### Task 8: Fulfilment: shipments list, return filters, refund IBANs

**Files:**
- Create: `services/fulfilment/cmd/fulfilment/admin.go`, `services/fulfilment/cmd/fulfilment/migrations/00N_refund_accounts.sql` (next free number), `services/fulfilment/cmd/fulfilment/admin_integration_test.go`
- Modify: `services/fulfilment/cmd/fulfilment/main.go` (`returnRequest`, `returnCreateRequest`, `requestReturn`, `listAdminReturns`, `reviewReturn`, `receiveReturn`, `adminUpdateShipment`, `operatorRole`, `consumeOrders`), `returnlinks.go` (`linkedReturnView`, `createLinkedReturn`)

**Interfaces:**
- Migration: `shipments.payment_method TEXT` with existing rows set to `'COD'`; `return_requests.refund_iban TEXT`, `refund_account_holder TEXT`, `refund_iban_last4 TEXT`.
- `OrderConfirmed` handling records `payment_method = data.paymentMethod` on the order's shipments (same transaction as `markReady`).
- `returnCreateRequest` gains `RefundIBAN string json:"refundIban"`, `RefundAccountHolder string json:"refundAccountHolder"`. When any shipment of the order has `payment_method='COD'`: IBAN must pass `iban.Valid` (400 `a valid refund IBAN is required for cash orders`) and holder must be 2–140 characters (400 `the account holder name is required`). Stored normalized with last 4.
- Customer JSON (`returnRequest`) gains `refundIbanLast4,omitempty`. Admin JSON adds `refundIban` and `refundAccountHolder` only when the caller has `refunds.manage`.
- `linkedReturnView` gains `needsRefundAccount bool`.
- `GET /v1/admin/returns?status=&orderId=` (`returns.read`), still an array.
- `PATCH /v1/admin/returns/{id}` → `returns.review`; `POST /v1/admin/returns/{id}/receive` → `returns.receive`; `PATCH /v1/admin/shipments/{id}/status` → `shipments.move`. Each records audit (`return.approve`/`return.reject`, `return.receive`, `shipment.move` with note `"<FROM>→<TO>"`) in its transaction.
- `GET /v1/admin/shipments?status=&orderId=&cursor=` (`shipments.read`) → `{ "items": [{ id, orderId, sellerId, sellerName, status, courier, trackingNumber, recipientName, recipientPhone, address, city, postalCode, itemCount, createdAt, updatedAt }], "nextCursor" }`; 50 per page; READY, DISPATCHED, IN_TRANSIT oldest first, others newest first.
- `func (s *service) clearRefundAccounts(ctx context.Context) (int64, error)`: nulls `refund_iban` and `refund_account_holder` where `(status='RECEIVED' AND received_at < now()-90d) OR (status='REJECTED' AND decided_at < now()-90d)`; run every 6 h from `main`.

- [ ] **Step 1: Failing integration tests:** `TestCashReturnRequiresRefundAccount` (COD without IBAN → 400; invalid → 400; valid spaced → 201 with last4; card order without IBAN → 201); `TestRefundIbanVisibleOnlyToFinanceRoles` (SUPPORT_AGENT list has no `refundIban`, FINANCE_AGENT has it); `TestRefundAccountsClearedAfter90Days` (RECEIVED 91 days → cleared, last4 kept; REJECTED 91 days → cleared; RECEIVED 10 days → kept); `TestOrderConfirmedRecordsPaymentMethod`; `TestAdminShipmentsListAndFilters`; `TestWarehouseCanReceiveButNotReview`; `TestReturnDecisionRecordsAudit` (outbox has `commerce.audit.v1` row in the same commit).
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** unit + integration pass.

### Task 9: Sellers: terms, payout account, detail, reinstatement

**Files:**
- Create: `services/sellers/cmd/sellers/migrations/00N_terms_payout_accounts.sql`, `services/sellers/cmd/sellers/payout_account.go`, `services/sellers/cmd/sellers/admin.go`, `services/sellers/cmd/sellers/sellers_integration_test.go` (or extend the existing one)
- Modify: `services/sellers/cmd/sellers/main.go` (`apply`, `dashboard`, `list`, `approve`, `suspend`, `resolve`, routes), `services/notifications/cmd/notifications/lifecycle.go` (`consumeSellerContacts`), notifications tests

**Interfaces:**
- Migration: `sellers.terms_version TEXT`, `sellers.terms_accepted_at TIMESTAMPTZ`; table `seller_payout_accounts(seller_id TEXT PRIMARY KEY REFERENCES sellers(id), iban TEXT NOT NULL, account_holder TEXT NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_by TEXT NOT NULL)`.
- `apply` requires `termsVersion` (1–32 chars) in the body, else 400 `accept the seller terms`.
- `POST /v1/seller/terms {"version"}` (owner) → 200 `{termsVersion, termsAcceptedAt}`.
- `GET /v1/seller/dashboard` (existing) gains `termsVersion`, `termsAcceptedAt`.
- `GET /v1/seller/payout-account` (owner) → `{ "maskedIban", "accountHolder", "updatedAt" }` or 404 when none. `PUT` same path `{iban, accountHolder}` (owner, approved or pending shop) → validates with `iban.Valid`, upserts, emits `SellerPayoutAccountChanged` with last 4.
- Internal resolve JSON gains `termsAccepted bool`.
- `GET /v1/admin/sellers` (`sellers.read`) items gain `contactEmail`, `taxNumber`, `businessAddress`, `termsAcceptedAt`, `payoutAccount {iban, accountHolder, updatedAt} | null`, `createdAt`.
- `GET /v1/admin/sellers/{id}` (`sellers.read`) same shape for one seller.
- `POST /v1/admin/sellers/{id}/reinstate` (`sellers.moderate`): SUSPENDED → APPROVED, emits `SellerReinstated`; 404 `suspended seller not found` otherwise.
- approve, suspend, reinstate → `sellers.moderate` + audit `seller.approve|suspend|reinstate`.
- Notifications: `SellerPayoutAccountChanged` → email to `contactEmail` (fallback `seller_contacts`), subject `Llogaria bankare e dyqanit u ndryshua | Pantreg`, body names the last 4 characters and says to write to support if they did not make the change; deduplicated by event ID with `withEvent`.

- [ ] **Step 1: Failing tests:** integration `TestApplyRequiresTerms`; `TestPayoutAccountOwnerOnly` (other user → 403; invalid IBAN → 400; valid → masked read; outbox has `SellerPayoutAccountChanged`); `TestReinstateRestoresApproval` (+ event + audit row); `TestAdminSellerDetailShowsPayoutAccountToFinance` (FINANCE 200 with IBAN, SUPPORT 403); `TestResolveReportsTerms`. Notifications unit `TestPayoutAccountChangeEmail`.
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** pass.

### Task 10: Catalog: restore listings on reinstatement, terms gate

**Files:**
- Create: `services/catalog/cmd/catalog/migrations/00N_suspended_from_status.sql`, `services/catalog/cmd/catalog/reinstate_integration_test.go`
- Modify: `services/catalog/cmd/catalog/main.go` (`consumeSellerEvents`, `approveListing`, `moderate`, `requireAdmin` removal, `submitListing`, `sellerIdentity`, `publishHomepageDraft`)

**Interfaces:**
- Migration: `products.suspended_from_status TEXT`; existing `SUSPENDED` rows get `'PENDING_REVIEW'`.
- Seller suspension writes `suspended_from_status = <previous listing_status>`; admin listing suspension writes NULL.
- `func queuePublished(ctx context.Context, tx pgx.Tx, productID, correlationID, causationID string) error`: reads the row and writes the `ProductPublished` outbox event; `approveListing` uses it.
- `SellerReinstated` (same consumer, same group): for the seller's `SUSPENDED` listings with non-NULL `suspended_from_status`: set status to it (PUBLISHED → `published=true` + `queuePublished`), clear the column. NULL ones stay suspended.
- `sellerIdentity` gains `TermsAccepted bool json:"termsAccepted"`; `submitListing` → 409 `accept the seller terms before submitting listings` when false.
- Admin listing routes and homepage routes use `staff.Require(..., staff.CatalogModerate)`; approve/reject/suspend/homepage publish record audit.

- [ ] **Step 1: Failing integration tests:** `TestSellerReinstatementRestoresListings` (PUBLISHED, DRAFT, PENDING_REVIEW restored; published one emits ProductPublished; one admin-suspended beforehand stays SUSPENDED); `TestLegacySuspendedListingsGoToReview`; unit `TestSubmitRequiresTerms` (resolve stub with `termsAccepted:false` → 409).
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** pass.

### Task 11: Settlements: payouts

**Files:**
- Create: `services/settlements/cmd/settlements/migrations/005_payouts.sql`, `services/settlements/cmd/settlements/payouts.go`, `services/settlements/cmd/settlements/payouts_integration_test.go`
- Modify: `services/settlements/cmd/settlements/main.go` (routes, `balances`, `sellerEarnings`, remove `createBatch` route `POST /v1/settlements/batches` after checking nothing calls it)

**Interfaces:**
- Migration: `payout_batches` gains `idempotency_key TEXT UNIQUE`, `request_hash TEXT`, `bank_reference TEXT`, `note TEXT`, `created_by TEXT`, `decided_by TEXT`, `paid_at TIMESTAMPTZ`.
- `POST /v1/admin/payouts` (`payouts.manage`, header `Idempotency-Key` required → 400 without) body `{sellerId, amountMinor, currency}`: same key and body → 200 with the existing payout; same key, other body → 409 `idempotency key reused with a different request`; new → 201. Records audit `payout.create`.
- `GET /v1/admin/payouts?status=&sellerId=` (`payouts.manage`) → `{ "items": [payout] }`, newest first, 100. `payout`: `id, sellerId, amountMinor, currency, status, bankReference, note, createdAt, updatedAt, paidAt`.
- `POST /v1/admin/payouts/{id}/paid {bankReference}` (3–64 chars) → CREATED → PAID, `paid_at=now()`, `SettlementUpdated`, audit `payout.paid`. Not CREATED → 409 `payout is not open`.
- `POST /v1/admin/payouts/{id}/cancel {reason}` (3–500 chars) → CREATED → CANCELLED, balance `available += amount`, ledger `CORRECTION +amount` with `reference_id = payout id`, `SettlementUpdated`, audit `payout.cancel`.
- `GET /v1/settlements/balances` → `payouts.manage`.
- `GET /v1/seller/earnings` gains `payouts` (last 50, same `payout` shape without `note`).
- `const defaultHoldDays = 14` used by `holdPeriod()`.

- [ ] **Step 1: Failing integration tests:** `TestPayoutCreateIsIdempotent` (two calls same key → one batch, balance debited once); `TestPayoutKeyReuseConflict`; `TestPayoutPaidOnce` (second paid → 409); `TestPayoutCancelReturnsBalance` (available restored; ledger PAYOUT −X and CORRECTION +X; second cancel → 409); `TestFinanceCanPayButSupportCannot`; `TestSellerEarningsListsPayouts`. Unit `TestSellerTermsMatchStorefront` reads `../../../../web/app/business.json` `sellerTerms.payoutHoldDays` and compares with `defaultHoldDays`.
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** pass.

### Task 12: Permissions and audit in reviews, fraud, payments, pricing, identity, commissions

**Files:** Modify `services/reviews/cmd/reviews/main.go` (`pending`, `moderate`), `services/fraud/cmd/fraud/main.go` (`listCases`, `resolveCase`, remove `requireAdmin`), `services/payments/cmd/payments/main.go` (`paymentReconciliation`, `raiffeisenRefund`, `manualRefund`), `services/pricing/cmd/pricing/main.go` (`createCoupon`, `listCoupons`, `deactivateCoupon`), `services/identity/cmd/identity/account.go` (`adminChangeRole`), `services/commissions/cmd/commissions/main.go` (rate constant), their tests.

**Interfaces:**
- reviews → `reviews.moderate` (+ audit `review.moderate`, note = new status); fraud → `fraud.decide` (+ `fraud.allow|deny`, note = review note); payments → `refunds.manage` (+ `refund.card|refund.manual`, note = reference); pricing → `catalog.moderate` (+ `coupon.create|deactivate`); identity role changes record `role.grant|revoke` (note = role) in the same transaction as `role_audit` (identity has an outbox; check, else add one with its relay).
- commissions: `const commissionPercent = 10` used in the calculation; `TestSellerTermsMatchStorefront` compares it with `business.json` `sellerTerms.commissionPercent`.
- Handlers that change state outside a transaction get one so the audit row commits with the change.

- [ ] **Step 1: Failing tests:** per service, a role test (SUPPORT_AGENT may moderate reviews; FINANCE_AGENT may refund; SUPPORT_AGENT may not refund or decide fraud) and an integration test asserting the audit outbox row exists after the action and not after a refused one.
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** `go test ./...` and `go test -tags integration ./...` pass; `go vet ./...`, `gofmt -l .` clean.

## Part C: Admin console

### Task 13: Console shell, gating, BFF and overview

**Files:**
- Create: `web/app/admin/staff.ts`, `web/app/admin/staff.test.mts`, `web/app/admin/staff-session.ts`, `web/app/admin/admin-shell.tsx`, `web/app/admin/admin-shell.module.css`, `web/app/admin/no-access.tsx`, `web/app/api/admin/admin-routes.ts`, `web/app/api/admin/admin-routes.test.mts`, `web/app/api/admin/counts/route.ts`, `web/app/admin/overview.tsx`
- Modify: `web/app/admin/layout.tsx`, `web/app/admin/page.tsx` (becomes the overview), `web/app/api/admin/[...path]/route.ts`, `web/package.json`

**Interfaces:**
- `staff.ts`: `type Permission` (the 16 strings), `allowed(role: string, permission: Permission): boolean` (from `staff-permissions.json`), `isStaff(role: string): boolean`, `type Section = { slug: string; href: string; label: string; group: "daily" | "money" | "market" | "admin"; permission: Permission; countKey?: CountKey }`, `sections: Section[]`, `sectionsFor(role: string): Section[]`, `type CountKey = "fraud" | "returns" | "refunds" | "listings" | "reviews" | "sellers" | "payouts" | "shipments"`.
- Sections (href → label → permission → group): `/admin` Përmbledhja overview daily; `/admin/orders` Porositë orders.read daily; `/admin/fraud` Shqyrtimi fraud.decide daily; `/admin/shipments` Dërgesat shipments.read daily; `/admin/returns` Kthimet returns.read daily; `/admin/refunds` Rimbursimet refunds.manage money; `/admin/payouts` Pagesat e shitësve payouts.manage money; `/admin/sellers` Shitësit sellers.moderate market; `/admin/listings` Produktet catalog.moderate market; `/admin/reviews` Vlerësimet reviews.moderate market; `/admin/coupons` Kuponat catalog.moderate market; `/admin/landing` Faqja kryesore catalog.moderate market; `/admin/staff` Stafi staff.manage admin; `/admin/activity` Aktiviteti audit.read admin. Group labels: Puna e ditës, Paratë, Tregu, Administrimi.
- `staff.ts` also exports the pure `gateFrom(status: number, me: unknown): StaffGate` where `type StaffGate = { state: "anonymous" } | { state: "customer" } | { state: "mfa"; email: string } | { state: "staff"; role: string; email: string; displayName: string }` (401 → anonymous; staff role with `mfaRequired` → mfa; staff role → staff; anything else → customer).
- `staff-session.ts` (server only): `getStaffSession(): Promise<StaffGate>` calls `GET ${COMMERCE_GATEWAY_URL}/v1/auth/me` with the request cookie and returns `gateFrom(...)`; `requirePermission(permission: Permission): Promise<Extract<StaffGate, { state: "staff" }>>` calls `notFound()` when the role lacks it.
- Layout: anonymous → `redirect("/login?next=/admin")`; customer → `<NoAccess />`; mfa → `<NoAccess mfa />` with a link to the account security section; staff → `<AdminShell role sections>{children}</AdminShell>`.
- `admin-routes.ts`: `resolveAdminRoute(method: string, path: string[]): { upstream: string; bodyLimit: number } | null`, a single allow-list covering the new endpoints: GET `orders`, `orders/summary`, `orders/{id}`, `fraud/cases`, `shipments`, `payouts`, `audit`, `sellers`, `sellers/{id}`, `settlements/balances`, plus the existing GETs; POST `fraud/cases/{id}/decision`, `payouts`, `payouts/{id}/paid`, `payouts/{id}/cancel`, `sellers/{id}/reinstate`, existing seller and product actions; PATCH `shipments/{id}/status`. IDs must match `/^[A-Za-z0-9_-]{1,128}$/`. Query strings pass through only for GET and only the keys `q,status,cursor,orderId,sellerId,actor,action,targetType,targetId`. Idempotency-Key header is forwarded.
- `GET /api/admin/counts` → `{ [key in CountKey]?: number | "50+" }`, only keys the role may see, from the upstream lists.

- [ ] **Step 1: Failing tests:** `staff.test.mts`: `sectionsFor` per role (WAREHOUSE_AGENT → overview, shipments, returns; FINANCE_AGENT → overview, orders, returns, refunds, payouts; SUPPORT_AGENT → overview, orders, shipments, returns, reviews; ADMIN → all 14); `mfa staff are sent to enrol` tests the pure `gateFrom(me: unknown): StaffGate` helper (mfaRequired true → `mfa`). `admin-routes.test.mts`: allowed paths map to the right upstream, unknown and malformed IDs → null, unknown query keys dropped.
- [ ] **Step 2:** FAIL. **Step 3:** implement. The shell: sidebar on wide screens (sticky, grouped, count badges from `/api/admin/counts`), `Sheet` menu on phones, current section highlighted, signed-in email and role shown. Overview: tiles for each count the role may see (linking to the section) and, with `orders.read`, today and 7-day order tiles from `/api/admin/orders/summary`.
- [ ] **Step 4:** tests pass; browser check of `/admin` as ADMIN (local stack).

### Task 14: Orders screens

**Files:** Create `web/app/admin/orders/page.tsx`, `orders-search.tsx`, `orders.module.css`, `web/app/admin/orders/[id]/page.tsx`, `order-detail.module.css`, `web/app/admin/labels.ts`, `web/app/admin/labels.test.mts`.

**Interfaces:**
- `labels.ts`: `orderStatusLabel(status)`, `shipmentStatusLabel(status)`, `returnStatusLabel(status)`, `payoutStatusLabel(status)`, `paymentMethodLabel(method)`, `fraudReasonLabel(code)` (`CUSTOMER_ORDER_VELOCITY` → "Shumë porosi nga i njëjti klient në pak kohë", `UNUSUAL_ITEM_QUANTITY` → "Sasi e pazakontë artikujsh"), `actionLabel(action)` for every audit action name in Task 4. Unknown codes fall back to the raw code.
- `/admin/orders`: search box (`q` in the URL), status select, results table (order number `#ABCD1234`, date, customer, city, total, payment, status badge), "Më shumë" via cursor. Empty state explains what can be searched.
- `/admin/orders/[id]` (server-rendered): header with number, status and total; lines with seller; price breakdown; contact and delivery; payment method; fraud decision; shipments for the order (`/v1/admin/shipments?orderId=`) with tracking; returns for the order (`/v1/admin/returns?orderId=`); links to fraud, shipments, returns and refunds sections when the role has them.

- [ ] **Step 1:** Failing `labels.test.mts` (every audit action has a label; unknown → raw). **Step 2:** FAIL. **Step 3:** implement. **Step 4:** tests pass; browser: search by short number, email and phone on the local stack.

### Task 15: Fraud review screen

**Files:** Create `web/app/admin/fraud/page.tsx`, `fraud-queue.tsx`, `fraud.module.css`. Modify `services/notifications/cmd/notifications/lifecycle.go` (`consumeFraudAlerts`): the alert links to `/admin/fraud`.

- [ ] **Step 1:** Implement: cases oldest first, each with order link, total, item count, score, reasons via `fraudReasonLabel`, waiting time; a warning badge after 20 h ("Rezervimi i stokut skadon pas 24 orësh"). Allow and deny buttons need a note (1–500 chars); after a decision the case leaves the list and a notice shows.
- [ ] **Step 2:** Browser: place an order that triggers review on the local stack (the smoke test's velocity pattern), allow it from the screen, check the order moves on and the activity log shows `fraud.allow`.

### Task 16: Shipments screen

**Files:** Create `web/app/admin/shipments/page.tsx`, `shipments-board.tsx`, `shipments.module.css`; add `nextShipmentStatuses(status: string): string[]` to `web/app/admin/labels.ts` with tests mirroring `validFulfilmentTransition` (READY → DISPATCHED, CANCELLED; DISPATCHED → IN_TRANSIT, DELIVERED; IN_TRANSIT → DELIVERED; final states → none). Check the Go function before writing the test and copy its rules exactly.

- [ ] **Step 1:** Failing test for `nextShipmentStatuses`. **Step 2:** FAIL. **Step 3:** implement: status tabs, rows with order number, shop, city, items, age; move buttons only with `shipments.move`; DISPATCHED asks for a tracking number. **Step 4:** pass; browser check.

### Task 17: Returns and refunds screens

**Files:** Create `web/app/admin/returns/page.tsx`, `returns-panel.tsx`, `web/app/admin/refunds/page.tsx`, `refunds-panel.tsx`, shared `web/app/admin/panels.module.css`. Move the returns and refunds code out of the old `web/app/admin/page.tsx`.

- [ ] **Step 1:** Implement. Returns: filter by status, approve/reject with note (`returns.review`), receive with restock or damaged (`returns.receive`); refund account holder and masked IBAN shown when present. Refunds: as today, plus for COD orders the full IBAN and holder from the order's return, with a copy button; the transfer reference stays required.
- [ ] **Step 2:** Browser: approve, receive and refund the smoke-test COD return as FINANCE_AGENT and ADMIN; SUPPORT_AGENT sees no IBAN.

### Task 18: Payouts screen

**Files:** Create `web/app/admin/payouts/page.tsx`, `payouts-board.tsx`, `payouts.module.css`.

- [ ] **Step 1:** Implement: table per shop (name from `/api/admin/sellers`, available and pending balance, payout account or a warning "Pa llogari bankare"); "Krijo pagesën" with amount defaulting to available (EUR input, sent as minor units) and a fresh `Idempotency-Key` per dialog open (the same key on retries of that dialog); list of open payouts with "Shëno si të paguar" (bank reference) and "Anulo" (reason); history of paid and cancelled payouts. Buttons disable while a request is in flight.
- [ ] **Step 2:** Browser: create, double-click create, mark paid, cancel another; balances update.

### Task 19: Sellers, moved sections and activity log

**Files:** Create `web/app/admin/sellers/page.tsx`, `sellers-panel.tsx`; `web/app/admin/listings/page.tsx`, `web/app/admin/reviews/page.tsx`, `web/app/admin/coupons/page.tsx`, `web/app/admin/staff/page.tsx` (wrapping `ListingReview`, `ReviewModeration`, `Coupons`, `UserRoles`); `web/app/admin/activity/page.tsx`, `activity-log.tsx`. Modify `web/app/admin/landing/page.tsx` only if it needs the shell's spacing. Delete the old sections from `web/app/admin/page.tsx` (now the overview).

- [ ] **Step 1:** Implement. Sellers: tabs pending / approved / suspended; expandable detail (contact email, tax number, address, terms accepted, payout account for `sellers.read`); approve, suspend (confirm), reinstate. Activity log: filters (staff email, action select from `actionLabel`, target ID), rows with time, who, action label, linked target (order → `/admin/orders/{id}`, seller → `/admin/sellers`, payout → `/admin/payouts`, return → `/admin/returns`), note; "Më shumë" by cursor.
- [ ] **Step 2:** `npm test`, `npm run lint`, `npm run build` pass; browser walk through every section as ADMIN and as each staff role (grant roles to test users with the staff screen).

## Part D: Shoppers and sellers

### Task 20: Refund IBAN on cash-order returns

**Files:** Modify the account return form (`web/app/account/page.tsx` return dialog) and the guest return-link page (find it via `return-links` in `web/app`), the BFF routes they post to, `web/app/return-requests.ts`.

- [ ] **Step 1:** When the order's `paymentMethod` is `COD` (account) or `needsRefundAccount` (link), show "IBAN për rimbursim" and "Emri i mbajtësit të llogarisë", validate with `isValidIban` before sending, explain why ("Porosia u pagua me para në dorë, prandaj rimbursimin e bëjmë me transfertë bankare."). Show "IBAN •••• 8906" on submitted returns.
- [ ] **Step 2:** Browser: request a return for a delivered COD order with a spaced lower-case IBAN; check it is stored and masked.

### Task 21: Seller panel: terms, payout account, payouts

**Files:** Modify `web/app/seller/page.tsx` (application form, dashboard, earnings), add BFF routes `web/app/api/seller/terms/route.ts`, `web/app/api/seller/payout-account/route.ts`.

- [ ] **Step 1:** Application form: required checkbox "Pranoj Kushtet për shitësit" linking `/kushtet-per-shitesit`, sends `termsVersion` from `business.json`. Approved shop without `termsAcceptedAt`: banner explaining listings cannot be submitted until accepted, with "Pranoj kushtet" button. Earnings: "Llogaria për pagesa" card (masked IBAN, holder, edit form with IBAN validation) and a payouts list (amount, status, bank reference, dates).
- [ ] **Step 2:** Browser as the smoke-test seller: accept terms, save IBAN, see the payout from Task 18 as PAID with its reference.

## Part E: Legal and help

### Task 22: Business details, release gate and support address

**Files:**
- Create: `web/app/business.json`, `web/app/business.ts`, `web/app/business.test.mts`
- Modify: `.github/workflows/ci.yml` (storefront job), `infrastructure/kubernetes/generate.py` (notifications `SUPPORT_EMAIL`), `docker-compose.yml` (notifications `SUPPORT_EMAIL: ${SUPPORT_EMAIL:-support@pantreg.example}`), `services/notifications/cmd/notifications/returns.go` and its test, `web/app/site-footer.tsx`, `web/app/account/page.tsx:918`, `web/app/orders/track/page.tsx:361,433`, `web/app/return-requests.ts:39`, `web/package.json`

**Interfaces:**
- `business.json`: `{ "placeholder": true, "legalName": "Pantreg SH.P.K. (shembull)", "businessNumber": "000000000", "address": "Rruga Shembull 1, 10000 Prishtinë, Kosovë", "supportEmail": "support@pantreg.example", "supportPhone": "+383 00 000 000", "supportHours": "E hënë – e premte, 09:00–17:00", "sellerTerms": { "version": "2026-12-11", "commissionPercent": 10, "payoutHoldDays": 14 } }`.
- `business.ts`: `export const business` (typed view of the JSON), `export const isPlaceholder: boolean`, `export const sellerTerms`.
- CI: storefront job step, only on `refs/tags/v*`: fail when `business.json` `placeholder` is true, with a message saying to fill in the company details.
- notifications: `func supportLine() string` reads `SUPPORT_EMAIL` once; empty → no support sentence.

- [ ] **Step 1: Failing tests:** `business.test.mts` (shape; `placeholder` boolean; terms numbers positive); notifications `TestReturnEmailsUseSupportEmail` (set → contains it; unset → no "@" support sentence and never `shopclass.al`).
- [ ] **Step 2:** FAIL. **Step 3:** implement; replace every `support@shopclass.al` in `web/app` and services. **Step 4:** pass; `rg -n "shopclass\.al" web/app services` returns nothing.

### Task 23: Legal and help pages

**Files:**
- Create: `web/app/legal/legal-page.tsx`, `web/app/legal/legal.module.css`, `web/app/kushtet/page.tsx`, `web/app/privatesia/page.tsx`, `web/app/kthimet/page.tsx`, `web/app/kushtet-per-shitesit/page.tsx`, `web/app/ndihme/page.tsx`, `web/app/kontakt/page.tsx`, `web/app/legal/pages.test.mts`
- Modify: `web/app/site-footer.tsx` (new column "Informacion" with the six links; "Na kontakto" → `/kontakt`), `web/app/login/auth-form.tsx:318`, `web/app/checkout/checkout-form.tsx:749`, `web/app/sitemap.ts` (if present), `web/package.json`

**Interfaces:**
- `LegalPage({ title, updated, intro, sections, children })` renders: title, "Përditësuar më <date>", an on-page contents list, sections with anchors, and a footer box with the company details from `business`. Each page exports `metadata` (title, description, canonical).
- `export const legalPages: { href: string; title: string }[]` in `legal-page.tsx` for the footer and the test.

- [ ] **Step 1: Failing test** `pages.test.mts`: `legalPages` has the six hrefs; each page file exists and exports `metadata` (read the files, check `export const metadata`).
- [ ] **Step 2:** FAIL. **Step 3:** write the pages from the spec's table, in plain Albanian, stating only what the platform does: 14-day return window from delivery, refund to card or to the given IBAN, 10% commission and 14-day hold from `sellerTerms`, cookies (session only), data locations (Google Cloud, Frankfurt), the Kosovo Information and Privacy Agency, rights via account export and deletion. Return-shipping payer, refund timing and excluded items carry a visible "[në pritje të konfirmimit]" marker until the owner answers. Link the acceptance sentences.
- [ ] **Step 4:** tests, lint, build pass; browser screenshots of each page at 1440 and 375 widths.

## Part F: Search names

### Task 24: Re-send changed seed products

**Files:** Modify `services/catalog/cmd/catalog/seed/demo_catalog.sql` (append one block); create or extend `services/catalog/cmd/catalog/seed_integration_test.go`.

- [ ] **Step 1: Failing integration test** `TestSeedResendsChangedProducts`: apply migrations and the seed; count `ProductPublished` outbox rows; apply the seed again → no new rows; change one product's `merchant_name`, apply again → exactly one new row for that product with the new name.
- [ ] **Step 2:** FAIL. **Step 3:** Append an outbox insert for every published product with ID `'catalog-seed-snapshot-' || p.id || '-' || md5(demo_product_snapshot(p)::text)` and `ON CONFLICT (id) DO NOTHING`. **Step 4:** pass; restart catalog locally; search cards show "Shitet nga Pantreg".

## Part G: Verification

### Task 25: Whole-system checks

**Files:** Modify `tests/compose-smoke.ps1`, `web/scripts/e2e-storefront.mjs`.

- [ ] **Step 1:** Smoke test additions: the COD return carries an IBAN (and one without is refused); a payout is created twice with one key (one batch), marked paid, and appears in seller earnings with the reference; `/v1/admin/audit` lists `return.approve`, `payout.create`, `payout.paid`; a FINANCE_AGENT session can list payouts and a SUPPORT_AGENT session gets 403.
- [ ] **Step 2:** E2E additions: the six legal pages load with their titles; footer links; `/admin` redirects anonymous visitors to sign-in.
- [ ] **Step 3:** Run everything: `go vet ./...`, `gofmt -l .`, `go test ./...`, `go test -tags integration ./...` (with `TEST_DATABASE_URL`), `cd web && npm test && npm run lint && npm run build`, rebuild changed images, `docker compose up -d`, `pwsh tests/compose-smoke.ps1`, the E2E script, `node scripts/ui-screenshots.mjs` for every new screen at desktop and phone widths.
- [ ] **Step 4:** Review the whole diff against the spec's goals and anti-goals; fix what fails.
