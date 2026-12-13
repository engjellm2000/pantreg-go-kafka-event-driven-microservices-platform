# Launch readiness, round 1: security, admin console, legal and help pages

Date: 11 December 2026 · Status: draft for the owner's approval

## Why

Pantreg is getting ready for real shoppers and sellers (owner's decision, 11 December). The audit
of the same day found the event-driven core sound and the storefront polished. What stands between
the platform and real customers is at the edges:

- Staff cannot run the marketplace day to day. Orders held for fraud review, seller payouts and
  shipment updates exist only as API calls. Support cannot look up an order. A suspended shop cannot
  be reinstated. Nothing records who did what. The `SUPPORT_AGENT` and `FINANCE_AGENT` roles can be
  granted but unlock nothing.
- Money has nowhere to go. No service stores an IBAN, so a cash-on-delivery refund or a seller
  payout cannot be paid without contacting the person outside the system.
- Sign-up and checkout tell shoppers they accept the Terms and the Privacy Policy, but neither page
  exists. There is no returns policy, help or contact page, and no seller terms. Support mail goes
  to the old `support@shopclass.al`.
- Two security items from the November readiness report are still open and matter at launch:
  storefront write routes accept cross-site requests (SEC-08), and guest checkout keeps name,
  phone and address in the browser unless the shopper unticks a box (SEC-10).
- Search shows "Shitet nga ShopClass" for 37 products the catalogue calls Pantreg.

## Goals

1. Staff can do every recurring operational task from the admin console, each role seeing only
   its own work, with every staff action recorded.
2. Refunds for cash orders and seller payouts can be paid by bank transfer from details held in
   the system, and the transfer reference is recorded.
3. The legal, policy and help pages exist, say only what the platform does, and are linked
   wherever shoppers and sellers are asked to accept them.
4. The two open storefront security items are closed, and staff roles with new powers need
   two-factor sign-in like administrators.
5. Search shows the current shop names.

## Non-goals (this round)

- Bank API integration: payouts and cash refunds are manual bank transfers with a recorded reference.
- Fiscalization, product variants, product Q&A, seller ratings, readable product URLs, a contact
  form with a backend, email change. These are later rounds.
- Removing `'unsafe-inline'` from the Content Security Policy (see Approaches).
- More than one staff role per person (see Constraints).
- Redesigning the customer account, checkout or seller panel beyond the fields named here.

## Anti-goals (failure even if it works)

- Legal or help text that promises anything the platform does not enforce.
- Customer contact details or IBANs visible to a role that does not need them, or written to logs.
- Admin screens that act around the services' own rules. Every action goes through a service API
  that checks the role itself; hiding a screen is never the only protection.
- Placeholder business details reachable by shoppers in production.
- An activity-log entry that can be lost, or that exists for a change that did not happen.

## Constraints

- Architecture rules in the README hold: database per service, transactional outbox, idempotent
  consumers, no service reads another's database, Kafka keys are aggregate IDs.
- The gateway signs one role per request: the person's highest role, in the order SUPER_ADMIN,
  ADMIN, FINANCE_AGENT, SUPPORT_AGENT, WAREHOUSE_AGENT (`identity.highestRole`). A person needing
  two staff jobs gets ADMIN. This round keeps that model.
- Albanian-first copy; plain CSS with the tokens in `web/app/tokens.css` and CSS modules; the
  shared components in `web/components/ui/`; no UI library.
- Every new service-side rule gets a Go test; database behaviour gets a `-tags integration` test
  with `platform/testdb`; storefront logic gets a `node --test` test.
- Compose, `infrastructure/kubernetes/generate.py` (and its generated output), CI and
  `contracts/TOPICS.md` stay in step with any new topic, route or setting.

## Approaches

**Admin console.** (1) One screen per job with a sidebar, gated by role. (2) Tabs on today's single
`/admin` page. Chosen: (1). Tabs would show every role everything, could not be linked to, and the
page already stacks seven sections.

**Activity log.** (1) Each service writes an `AdminActionRecorded` event to its own outbox in the
same transaction as the admin change, and one consumer projects the events into a table.
(2) The gateway logs admin requests. Chosen: (1), projected by the existing analytics service into
its own table with its own retention. Logging at the gateway (2) is not tied to the change, so an
entry can be lost or recorded for a change that rolled back. A dedicated `audit` service was
considered and set aside for now: it costs another database, Cloud SQL instance, secrets,
manifests and CI image for one table, and analytics already consumes events and is deployed.
Moving it out later only means pointing a new consumer at the same topic.

**Legal pages.** (1) Pages in the code. (2) Pages editable in the admin, like the homepage.
Chosen: (1). Legal wording needs history and review. The admin editor has no versioning, and
building one is out of scope.

**Content Security Policy.** Removing `'unsafe-inline'` needs a nonce per request. In Next.js
that makes every page dynamically rendered and switches off the ISR caching that the 4 December
speed work relies on. Kept as is; React's escaping and the escaped JSON-LD remain the defence.
Revisit if the pages stop being cached anyway.

## Design

### 1. Security

1. **Cross-site writes refused.** In `web/proxy.ts` (it already runs for `/api/:path*`), a
   request with method POST, PUT, PATCH or DELETE passes only if:
   - `Sec-Fetch-Site` is `same-origin` or `none`, or
   - `Origin` equals the storefront's own origin: the origin of `APP_PUBLIC_URL`, or the
     request's own host when that is unset in development.

   A request with neither header passes. That is not a browser, so it cannot be a cross-site
   forgery, and scripts and smoke tests keep working. Anything else gets 403 with the usual JSON
   error. No current route takes a legitimate cross-site POST: Apple sign-in uses
   `response_mode=query`, and the bank redirects the browser with GET.
   The check is a pure function with a unit test.
2. **Guest details not kept by default.** In `checkout-form.tsx` the "remember my details" box
   starts unticked for guests. If details were saved earlier on this device, it starts ticked, so
   their earlier choice stands. Signed-in shoppers are unaffected.
3. **Two-factor sign-in for every staff role.** With `IDENTITY_REQUIRE_ADMIN_MFA=true`, identity
   already treats an ADMIN or SUPER_ADMIN without TOTP as a customer. The same now applies to
   FINANCE_AGENT, SUPPORT_AGENT and WAREHOUSE_AGENT, since they gain customer data and money
   actions. The storefront's prompt to enrol shows for them too.
4. **One permission table.** Add `platform/staff` with the role-to-permission table below, and use
   it in every admin handler touched in this round. The three local `requireAdmin` copies (catalog,
   fraud, identity) are replaced. `httpx.IsPlatformAdmin` stays for callers not touched here.

### 2. Admin console

#### 2.1 Roles and permissions

The table is enforced in the services (`platform/staff`) and mirrored in the storefront only to
decide what to show. ✓ = allowed, R = read only, blank = hidden and refused.

| Permission | SUPER_ADMIN | ADMIN | SUPPORT | FINANCE | WAREHOUSE |
|---|---|---|---|---|---|
| Overview | ✓ | ✓ | ✓ | ✓ | ✓ |
| Orders: search and detail | ✓ | ✓ | ✓ | R | |
| Fraud review: decide | ✓ | ✓ | | | |
| Shipments: list and move | ✓ | ✓ | R | | ✓ |
| Returns: approve or reject | ✓ | ✓ | ✓ | | |
| Returns: mark received | ✓ | ✓ | ✓ | | ✓ |
| Refunds: record or send | ✓ | ✓ | | ✓ | |
| Seller payouts | ✓ | ✓ | | ✓ | |
| Sellers: approve, suspend, reinstate | ✓ | ✓ | | | |
| Sellers: see payout account | ✓ | ✓ | | ✓ | |
| Listings, reviews, coupons, homepage | ✓ | ✓ | reviews only | | |
| Staff roles | ✓ | as today | | | |
| Activity log | ✓ | ✓ | | | |

Each section shows only the work its role can act on. Overview tiles follow the same table.

#### 2.2 Screens

`/admin` gets a layout with a sidebar on wide screens and the existing `Sheet` as a menu on
phones. Sections are grouped into four headings: daily work, money, marketplace, administration.
Items with waiting work show a count. The layout asks `/api/auth/me` for the role on the server. A
visitor without a staff role is sent to sign-in, or gets a "no access" page if signed in. A staff
member who still needs two-factor sign-in is sent to enrol.

| Route | Section | Content |
|---|---|---|
| `/admin` | Overview | Waiting-work tiles linking to their sections: held for review, returns to review, refunds owed, listings and reviews to moderate, sellers to approve, sellers with money to pay out, shipments ready to send. Plus orders placed today and in the last 7 days (count and total, excluding failed and cancelled ones), and how many of those are paid. |
| `/admin/orders` | Orders | Search by order number (full ID or the 8-character `#ABCD1234` form shown to customers), email or phone, with a status filter. Newest first, keyset paging. |
| `/admin/orders/[id]` | Order | Status, lines with seller, price breakdown, contact and delivery, payment method and state, fraud decision, each seller's shipment and tracking, returns, and links to act in the other sections. |
| `/admin/fraud` | Fraud review | Held orders, oldest first, with how long each has waited. A warning shows after 20 h, because the stock hold ends at `INVENTORY_REVIEW_HOLD_HOURS` (24 h). Each case shows the order summary and the reasons in plain Albanian. Allow or deny, with a required note. |
| `/admin/shipments` | Shipments | Tabs by status: ready, dispatched, in transit, delivered, cancelled. Rows show order number, shop, city, item count and age. The allowed next status comes from the existing transition rules; a tracking number is asked for on dispatch. |
| `/admin/returns` | Returns | Today's returns panel, moved here. It also shows the refund IBAN holder name to roles that can see refunds. |
| `/admin/refunds` | Refunds | Today's refunds panel, moved here. For a cash order it shows the IBAN and holder the shopper gave. The transfer reference stays required. |
| `/admin/payouts` | Seller payouts | Per shop: available and pending balance and payout account, or a warning that none is on file. Create a payout (amount defaults to the available balance). Created payouts can be marked paid with the bank reference, or cancelled with a reason, which returns the money to the available balance. |
| `/admin/sellers` | Sellers | Today's panel, plus contact email, tax number, address, reinstate for suspended shops, and the payout account for roles allowed to see it. |
| `/admin/listings`, `/admin/reviews`, `/admin/coupons`, `/admin/staff` | | Today's components, each moved to its own page. |
| `/admin/landing` | Homepage | Unchanged, now inside the console layout. |
| `/admin/activity` | Activity log | Newest first. Filter by staff member, action and target. Each row shows time, who (name or email and role), the action in Albanian, the target linked to its screen, and the note. |

#### 2.3 Backend changes

- **orders**: `GET /v1/admin/orders?q=&status=&cursor=` searches the order ID or its 8-character
  prefix, `contact_email` (exact, case-folded) and `contact_phone` (digits only), newest first.
  `GET /v1/admin/orders/{id}` returns the full order. `GET /v1/admin/orders/summary` returns
  counts by status, and orders placed today and in 7 days (count and total, excluding failed and
  cancelled ones), with how many of those are paid. Indexes are added where the search needs them.
- **fulfilment**: `GET /v1/admin/shipments?status=&cursor=`, and `GET /v1/admin/returns?orderId=`
  as a filter.
- **Return requests for cash orders** need a refund IBAN and account holder name. This applies to
  the account form and the emailed guest return link alike. Card orders need neither. The IBAN is
  validated (country length and mod-97), stored on the return, and shown in full only to roles
  that record refunds. The shopper sees the last four characters. It is cleared, keeping the last
  four, 90 days after the return is received.
  Fulfilment learns the payment method from `OrderConfirmed`: every cash order passes through it,
  and card orders do not. A shipment with no recorded method is a card order, except shipments
  created before this change. Those count as cash, because cash was the only live method.
- **sellers**:
  - A `seller_payout_accounts` table (IBAN, account holder, updated at and by).
  - `GET/PUT /v1/seller/payout-account`. Only the shop owner may change it; owner and manager may
    read it masked. A change emails the shop's contact address, so a hijacked account cannot
    quietly redirect payouts.
  - `GET /v1/admin/sellers/{id}` for the detail view.
  - `POST /v1/admin/sellers/{id}/reinstate` (SUSPENDED → APPROVED) emits a new
    `SellerReinstated` event.
  - Applying now requires accepting the seller terms. The version and time are stored. Shops
    approved earlier see a notice in the seller panel and accept once. Until they do, they cannot
    submit listings.
- **catalog**: the seller-suspension consumer records each listing's status before suspension in a
  new `suspended_from_status` column. Admin suspensions of a single listing leave it empty. On
  `SellerReinstated`, those listings go back to their recorded status, and previously published
  ones are republished. Listings suspended before this change, with nothing recorded, go to
  `PENDING_REVIEW`.
- **settlements**:
  - Creating a payout requires an `Idempotency-Key`, so a double click cannot pay twice.
  - `GET /v1/admin/payouts?status=` lists payouts.
  - `POST /v1/admin/payouts/{id}/paid` takes a bank reference and sets PAID.
  - `POST /v1/admin/payouts/{id}/cancel` takes a reason and sets CANCELLED, with a CORRECTION
    ledger entry that returns the amount to available.
  - Both work only from CREATED and publish `SettlementUpdated`.
  - The seller's earnings view lists payouts with status and reference.
- **payments**: refunds and reconciliation follow the permission table, so FINANCE_AGENT can use
  them.
- **Activity log**:
  - `platform/audit.Record(ctx, tx, r, action, targetType, targetID, note)` writes
    `commerce.audit.v1.AdminActionRecorded` to the caller's outbox in the caller's transaction.
  - The actor comes from the verified principal headers. The gateway adds the staff member's email
    on `/v1/admin/*` routes.
  - Recorded actions:
    - sellers: approve, suspend, reinstate
    - catalog: listing approve, reject, suspend; homepage publish
    - reviews: moderate
    - fraud: decide
    - payments: card refund, manual refund
    - fulfilment: return review and receive, admin shipment move
    - settlements: payout create, paid, cancel
    - pricing: coupon create and change
    - identity: role grant and revoke
  - Handlers that change state without a transaction get one.
  - analytics consumes the topic into `admin_actions`. Rows are idempotent on event ID and kept
    forever, outside the 30-day purge. It serves `GET /v1/admin/audit`.
- **gateway**:
  - Routes `/v1/admin/orders` → orders, `/v1/admin/payouts` → settlements,
    `/v1/admin/audit` → analytics.
  - Adds staff email on admin routes.
- **contracts**: `AdminActionRecorded`, `SellerReinstated`, `SettlementUpdated` and their data
  types. Add `commerce.audit.v1` to `TOPICS.md`, Compose `kafka-init` and `generate.py`, with
  365-day Kafka retention.
- **storefront BFF**: `web/app/api/admin/*` routes for each new endpoint, following
  `admin-proxy.ts` (allow-listed paths, size-limited bodies, correlation headers).

### 3. Legal and help pages

Customer-facing Albanian routes, server-rendered and cached like other static pages:

| Route | Page | Draws on |
|---|---|---|
| `/kushtet` | Terms of use and sale | Marketplace model (Pantreg and partner shops; the seller of record invoices); when an order is accepted; prices in EUR with VAT; delivery fee per shop and estimates; Kosovo addresses only; payment methods (card only while it is live); cancellation before dispatch; returns (links to `/kthimet`); review rules |
| `/privatesia` | Privacy and cookies | Data held and why: account, addresses, orders, refund IBANs, review photos with metadata removed. Who receives it: the selling shop, couriers, Raiffeisen, the email provider, Google Cloud in Frankfurt, and sign-in providers. How long it is kept. Rights: export and delete from the account (both exist). Cookies: only the sign-in session; cart, saved items and recently viewed stay in the browser; no advertising or tracking cookies, so no consent banner. The Kosovo Information and Privacy Agency |
| `/kthimet` | Returns and refunds | 14 days from delivery (enforced); how to ask (account or email link); item condition; refund method (card back to card, cash to the IBAN given); owner's answers on return shipping, refund timing and excluded items |
| `/kushtet-per-shitesit` | Seller terms | Approval; listing review; commission (10%, the `commissions` service); earnings held 14 days (`SETTLEMENT_HOLD_DAYS`) before payout; payouts by bank transfer to the IBAN on file; suspension and reinstatement |
| `/ndihme` | Help centre | Short answers on ordering, paying, delivery, tracking, returns, account and selling, each linking to the page or action |
| `/kontakt` | Contact | Support email, phone and hours; company details; link to help |

- **Business details** (legal name, business number, address, support email, phone, hours) are
  public and the same in every environment. They live as constants in `web/app/business.ts`,
  committed alongside the legal text.
  - They are not environment variables: pages and the footer are prerendered at build time,
    which would bake in empty values.
  - Until the owner supplies them, the constants hold obviously fake example values and
    `isPlaceholder` is true.
  - CI's production release job (v* tags) fails while `isPlaceholder` is true, so placeholders
    can never reach shoppers. Staging and local development are unaffected.
  - The notifications service gets the support address as `SUPPORT_EMAIL`, with the same value
    set in Compose and the generated manifests.
- Every page shows "Përditësuar më <date>". The date is a constant per page, changed with the text.
- **Links**:
  - The footer gains a column with the six pages. "Na kontakto" points to `/kontakt`, and the
    support address comes from `SUPPORT_EMAIL`.
  - The sign-up and checkout acceptance sentences link to `/kushtet` and `/privatesia`.
  - The seller application links to `/kushtet-per-shitesit`, and the box must be ticked.
  - Order and return emails use `SUPPORT_EMAIL`: notifications gets the same variable, replacing
    the hard-coded address in `returns.go`.
- The commission rate and hold days in the seller terms come from the same module. A unit test
  checks them against the Go constants and defaults, so the page cannot drift from the code.
- The texts are drafts written from the platform's behaviour. The doc and the final report say
  plainly that a lawyer must review them before launch.

### 4. Search shows current shop names

The demo seed emits `ProductPublished` with fixed event IDs (`seed-<id>`,
`catalog-category-hierarchy-v1-<id>`) and `ON CONFLICT DO NOTHING`. A changed seed is never
re-sent, and consumers would skip a reused ID anyway. The seed's event ID will include a hash of
the snapshot, so a changed product is sent once more and an unchanged one is not. On the local
stack, restarting catalog fixes the 37 products. This only affects the development seed; real
listings publish through the normal flow.

## Testing and verification

- **Go**:
  - Permission table unit tests and an authorization matrix test for every new or changed admin
    route (anonymous, customer, seller, each staff role).
  - IBAN validation.
  - Audit event construction.
  - Integration tests: admin order search; payout idempotency, paid and cancel with a ledger that
    balances; payout-account ownership; reinstatement restoring listing states; a cash-order
    return requiring an IBAN; audit projection idempotency and its exemption from the purge.
- **Storefront**:
  - Unit tests for the cross-site check, the IBAN validator, the role-to-sections map and the
    business-details health rule.
  - The E2E script gains admin console and legal page checks.
  - Screenshots of every new screen at desktop and phone widths.
- **Compose smoke** gains: a cash-order return with an IBAN; a payout created, paid and visible to
  the seller; an activity-log entry for each.
- `go vet`, `gofmt`, `npm test`, `npm run lint`, `npm run build` stay clean.

## Left to the builder

Exact Albanian labels within the existing voice; layout inside the design system; page sizes and
sort orders; index choices; how the masked IBAN is shown; migration file numbering.

## Needs the owner

1. Company legal name, business number (NUI), registered address; support email, phone and hours.
2. Returns: who pays return shipping; how soon a refund is paid once the item is back (the legal
   ceiling is 14 days); whether any items cannot be returned (for example, opened perfume).
3. Confirm the seller terms as the code has them: 10% commission, earnings held 14 days.
