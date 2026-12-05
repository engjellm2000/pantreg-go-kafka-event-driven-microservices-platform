# Test report: 2026-12-01

These tests ran on the local Compose stack: 42 containers on an 8-vCPU / 16 GB Docker Desktop VM on Windows, with the load generator on the same host.

They cover branch `feat/storefront-redesign`, which is the storefront redesign plus the fixes listed under "Bugs found and fixed".

## Summary

| Area | Result |
| --- | --- |
| Go format and vet | Clean |
| Go unit tests (`go test ./...`) | All packages pass |
| Go race detector and integration tests against Postgres (`-race -tags integration`, in `golang:1.27.4` plus `postgres:17-alpine`) | 28/28 packages pass. Integration tests ran rather than skipped: 45 passes in orders, payments, inventory and eventbus alone. |
| Storefront unit tests, lint, typecheck, `next build` | 15/15 tests pass; lint, typecheck and build are clean |
| `npm audit --omit=dev` | 0 vulnerabilities. The full audit shows 1 critical issue in dev-only `cross-spawn` (via eslint), which predates this work. |
| API end to end (`tests/compose-smoke.ps1`) | Pass. Covers seller → listing → COD checkout → fulfilment → delivered → paid → invoiced → commission accrued. |
| Browser end to end (`npm run test:e2e`, new) | 21/21 steps pass at desktop and mobile widths. An early intermittent failure turned out to be in the test itself; see "Browser end to end". |
| Load: browse and checkout mix | 0 errors; matches the 2026-11-30 baseline |
| Stress: browse ramp, checkout bursts | Throughput levels off without errors. Two bugs found and fixed. |
| Chaos: kill orders service, Kafka broker, orders database | No lost or duplicated orders, and no new dead letters |
| Soak: 10 minutes of mixed load | No memory growth. 1,030 browse requests per second sustained. |

## Load

The baseline profile was `go run ./tests/load -scenario all -duration 60s -concurrency 32 -customers 120`. This means 32 browse workers plus 120 shoppers, each placing 3 COD orders. The table shows the median of three warm runs. The first run after a rebuild is cold and much slower, so it was discarded.

| Endpoint | rps | p50 | p95 | p99 | Errors |
| --- | --- | --- | --- | --- | --- |
| `GET /v1/products` | 442–470 | 27 ms | 96–106 ms | 183–214 ms | 0 |
| `GET /v1/products/{id}` | 245–258 | 23 ms | 86–98 ms | 160–207 ms | 0 |
| `GET /v1/search` | 194–204 | 14 ms | 60–63 ms | 151–156 ms | 0 |
| `POST /v1/checkouts` | 6 | 0.8–0.9 s | 1.1–1.3 s | 1.2–1.4 s | 0 |
| Checkout → CONFIRMED | — | 12.8–13.1 s | 14.8–15.2 s | 15.1–15.8 s | 0 |

The same profile scored 447 rps for products and a 11.7 s / 14.5 s (p50 / p99) saga in the report of 2026-11-30.

`tests/load/stages.py` broke down 1,080 orders, all CONFIRMED. Most of the time is queueing between steps on a saturated host, not slow work in any one step:
- CheckoutStarted → order created: 2.1 s p50
- reserved and assessed → PaymentRequested: 2.4 s p50
- PaymentRequested → CONFIRMED: 3.0 s p50

## Stress

**Browse ramp** (`-scenario browse`, 30 s per step):

| Concurrency | Total rps | Products p50 / p99 | Errors |
| --- | --- | --- | --- |
| 32 | 1,180 | 27 ms / 113 ms | 0 |
| 64 | 1,380 | 48 ms / 179 ms | 0 |
| 128 | 1,385 | 97 ms / 375 ms | 0 |
| 256 | 1,343 | 212 ms / 641 ms | 0 |
| 512 | 1,137 | 446 ms / 1.6 s | 40% "connection refused" |

The gateway levels off at about 1,380 rps on this host. Beyond that it queues; it doesn't fail.

The refusals at 512 come from Docker Desktop's Windows port forwarder, not the gateway. The same 512-connection probe run inside the Compose network completed 15,360 of 15,360 requests.

**Checkout bursts** (`-scenario checkout`, each shopper places 3 orders at once):

| Shoppers | Orders | Result |
| --- | --- | --- |
| 120 | 360 | All accepted at 97 checkouts/s. Saga p50 8.2 s, p99 10.6 s. |
| 200 | 600 | All accepted. Saga p50 13.9 s. |
| 400 (before fix) | 1,200 | 39 got HTTP 503, but 12 of those orders had in fact been placed (ghost orders). See bug 2. |
| 400 (after fix) | 1,200 | All 1,200 accepted and 1,200 in the database. Checkout p99 13 s under overload. Saga p50 49 s. |

**Storefront server rendering** (`tests/performance` against `:3000`, concurrency 32). The Next.js process is CPU-bound at about 1.2 cores while the backends sit idle. The redesigned shell is heavier than the old one. The figures below compare the old and new storefront side by side on the same stack, in noisy conditions:

| Page | Before (6f14a05) | After | HTML before → after |
| --- | --- | --- | --- |
| `/` | 16–24 req/s | 10–15 req/s | 133 → 330 KB |
| `/search?category=Teknologji` | 27–44 | 19–24 | 83 → 188 KB |
| `/products/{id}` | 44–49 | 28–33 | 47 → 109 KB |
| `/merchants` | 58–74 | 43–46 | 26 → 68 KB |

Two changes recovered part of this:
- Lean product props for client components, so descriptions and spec tables are no longer serialised once per card.
- The mega menu now renders only while open.

The bigger lever was page caching, added afterwards (see "Page caching").

## Page caching (ISR)

Home and product pages are now on-demand ISR with `revalidate = 60`. Each page renders on its first request, is served from cache afterwards, and is regenerated in the background at most once a minute.

The catalog data behind these pages was already cached for 60 s. Stock, favourites, reviews and the cart load in the browser, so they stay live.

| Page (concurrency 32) | Rendered per request | Cached |
| --- | --- | --- |
| `/` | 10–15 req/s, p50 2.0–3.1 s | 150 req/s, p50 195 ms, p99 437 ms |
| `/products/{id}` | 28–33 req/s, p50 0.9–1.1 s | 250 req/s, p50 115 ms, p99 330–380 ms |

How it works:
- **Home route:** `/` is rewritten to `/storefront-home/current`, a dynamic segment with an empty `generateStaticParams`. This keeps the home page from being prerendered during `next build`, when the Docker build cannot reach the backend.
- **Draft preview:** the admin preview moved from `/?preview=draft` to the dynamic route `/preview/landing`; the old URL redirects there. Checked: the editor's "Pamje paraprake" saves the draft and shows it with the preview banner, and the public home is unchanged.
- **Publishing:** the published homepage config is fetched with a 60 s revalidate and tag `homepage`. Publishing calls `revalidateTag("homepage", { expire: 0 })` and `revalidatePath`, so a new homepage appears straight away. This path was not exercised, because publishing would replace the live homepage.
- **Catalog outage:** in production, a cached page throws instead of rendering the sample-product fallback. Next then keeps serving the last good page; with no cached copy yet, visitors get the error page with a retry button.
- **Verified behaviour:** `x-nextjs-cache` goes MISS → HIT, then STALE → HIT after 60 s. Unknown products still return 404. Random product URLs don't grow the disk cache; pages live in Next's bounded in-memory cache.

Trade-offs:
- A page can be up to about 2 minutes behind the catalog: a 60 s page window on top of the 60 s data cache. A new product's URL that was requested before approval can return a cached 404 for up to 60 s.
- Free-text search still renders per request at about 40 req/s, because each query is different.

### Category pages

Category browsing moved to path URLs, cached the same way as product pages:

| Page (concurrency 32) | `/search?category=` (per request) | `/c/...` (cached) |
| --- | --- | --- |
| Department (`/c/teknologji`) | 19–27 req/s, p50 1.1–1.6 s | 174 req/s, p50 169 ms |
| Subcategory (`/c/teknologji/telefona`) | — | 230 req/s, p50 134 ms |

How the URLs work:
- **Slugs:** each URL segment is the category name without diacritics or `&` (`Fëmijë & bebe` → `femije-bebe`), resolved against the fixed taxonomy. Unknown slugs return 404.
- **Redirects:** `proxy.ts` sends `/search?category=X` (category only) to `/c/...` with a 308. It also sends uppercase or accented spellings to the canonical slug, so each category has one cache entry. Malformed encodings return 400.
- **Refinements:** brand, seller, price, sort or page change the URL to `/search?…`, which still renders per request. Clearing back to the bare category returns to the `/c/...` URL.
- **Sitemap:** lists all 118 category URLs.

Findings while testing (existing issues):
- Malformed percent-encoding in `/products/` and `/merchants/` URLs returns 500 from Next.js. The new `/c/` route answers 400.

## Chaos

Each run sent a burst of 360 COD orders, then killed a dependency 3 s in.

| Fault | Downtime | Outcome |
| --- | --- | --- |
| `docker compose kill orders` | about 2 min | All 360 confirmed after restart, 0 duplicate orders, 360 reservations and 360 payment requests (exactly one each). |
| `docker kill` Kafka broker | 21 s | All 360 confirmed within about 75 s; the outbox drained to 0 unpublished rows. |
| `docker kill orders-db` | 15 s | All 360 confirmed, 0 duplicates. |

No chaos run added messages to any dead-letter queue after the bug 1 fix.

## Soak

The soak ran for 10 minutes: 16 browse workers plus 200 shoppers, 600 orders in total.
- Browse: 1,030 rps combined, p99 under 90 ms, 0 errors.
- Total container memory went from 3,842 MiB to 3,447 MiB. Only `orders-db` grew, by 47 MiB of buffer cache.
- 51 of 600 checkouts failed in the opening burst. These were gateway 5 s timeouts, and they led to bug 2.

## Bugs found and fixed

1. **Order workflow events dead-lettered under normal load**
   - **Where:** `services/order-processing`
   - **What happened:** OrderPlaced and ReservationMade for the same order were consumed at the same moment. Both found no workflow row, because `SELECT … FOR UPDATE` cannot lock a missing row, so both inserted. The loser failed on `order_workflows_pkey`. Unique violations count as permanent, so the event went straight to the DLQ: 43 inventory and 25 orders messages built up over the day's runs.
   - **Customer impact:** none seen. Later events carried every workflow to READY_FOR_FULFILMENT, but a status change was being dropped.
   - **Fix:** `INSERT … ON CONFLICT DO NOTHING`, then lock and update. Regression test `TestConcurrentFirstTransitionsForOneOrderBothApply` reproduced the failure before the fix and passes 3/3 under `-race` after it. The DLQs stayed flat through every later run.
2. **Customers told "checkout failed" for orders that were placed**
   - **Where:** gateway, checkout, pricing and storefront
   - **What happened:** at about 200 or more simultaneous checkouts, the gateway's 5 s upstream timeout answered 503 while checkout still committed. In the 400-shopper burst, 12 such ghost orders were created.
   - **Fixes:**
     - The gateway gives `/v1/checkouts` the 25 s budget already used for payment routes.
     - The storefront route's budget went from 10 s to 18 s, so the time limits now get longer from the inside out (gateway, then storefront API, then browser).
     - The checkout page shows an Albanian "safe to retry" message for 5xx and "in progress" errors. The retry reuses the idempotency key, so it returns the existing order. Previously the page showed the gateway's English text.
     - Pricing now returns gRPC status codes (`Unavailable`, `NotFound`, `FailedPrecondition`), and checkout maps outages and timeouts to 503 instead of 409/422. A pricing timeout used to be reported as "quote could not be consumed", which tells the client not to retry.
   - **Tests:** `TestCheckoutUsesSlowUpstreamBudget`, `TestPricingUnavailableSeparatesOutagesFromRejections` and `TestUseQuoteErrorCodes`.
   - **Result:** after the fix, the 400-shopper burst had 1,200 accepted and 1,200 in the database.
3. **Storefront accessibility**
   - **What happened:** the 404, error and draft-unavailable pages had no `h1`; the browser E2E structural checks caught it.
   - **Fix:** `EmptyState` now takes a heading level.

## Browser end to end

An intermittent "two `h1`" failure (2 of 12 runs) turned out to be in the test. The second heading sat in `div#S:0[hidden]`, Next's hidden streaming container: while a streamed segment is swapped in, its content briefly exists twice. Visitors never see it. The structural check now ignores hidden containers, and 6 further runs were all green.

## Brand search (fixed)

**Cause:** the demo catalogue seed published several `ProductPublished` events per product, all with the same timestamp. The `search-category-v2-*` and `seed-*` batches carried partial payloads, without brand, images, description or tax category, and sorted last. Consumers treat the event as a full snapshot, so search ended up with no brand on any of its 49 products and no images.

That is why:
- the brand facet was empty;
- `brand=` returned nothing;
- the storefront had to fill in search result images from the catalog.

Pricing reads the same events, so it lost the tax category the same way.

**Fix:**
- **Seed:** every seed event now uses one `demo_product_snapshot(p)` function. A final `catalog-snapshot-v3-*` batch repairs databases that were seeded earlier, on the next catalog start. After deploying, all 49 indexed products have a brand and images.
- **Facets:** facets were computed from the text query alone, so inside Teknologji the brand list offered perfume brands that led to empty pages. Brand, seller, seller-type and currency facets now apply every active filter except their own. The category facet still counts across the whole query, so the tree stays navigable.

| Check | Result |
| --- | --- |
| Teknologji brand facet | Acer 1, Apple 22, Logitech 1, Samsung 6 (was empty) |
| `brand=Apple` in Teknologji | 22 results, all Apple, all with images (was 0) |
| `TestFacetsAreScopedToOtherActiveFilters` (Postgres) | Fails on the old code (Lattafa in Teknologji); passes now |
| `TestDemoSeedPublishesFullProductSnapshots` | Fails if any seed event goes back to a partial payload |
| Browser E2E | The brand facet on `/c/teknologji` lists only tech brands, and picking Apple shows only Apple products |

**Loading skeleton removed:** the root `app/loading.tsx` wrapped every page in a streaming boundary. Even cached pages shipped the skeleton first and their content in a hidden `div#S:0`, and React 19 can keep that hidden until the page's images load. With the boundary removed, every page (home, category, product, search, merchants) arrives with its content directly in the HTML: no skeleton, no hidden segments.

An A/B test with three alternating rounds on the same stack found search throughput unchanged or slightly better: 24.5–26.4 req/s without the skeleton, against 20.6–24.1 with it. Cached pages are unaffected. The browser E2E passes 21/21 on two runs.

## Race conditions (`go run ./tests/race`, new)

Each scenario releases its requests from a barrier, so they hit the gateway at the same instant. The final state is then checked in the service databases.

| Scenario | Result |
| --- | --- |
| 5 units left, 40 simultaneous buyers | Exactly 5 confirmed and 35 failed; stock 0 available, never negative |
| Double-click: 20 identical requests, one idempotency key | 1 checkout and 1 order; all 20 get the same 202 (after fix 1 below) |
| One quote submitted 10 times with different keys | Accepted once, 1 order |
| Coupon limited to 3 uses, 25 simultaneous shoppers | Exactly 3 accepted, `redemptions` = 3 |
| 5 simultaneous cancels while the order is processing | Exactly one 200, order CANCELLED, reservation RELEASED (15/15 runs after fix 2 below) |

Bugs found and fixed:
1. **Double-clicked checkout told the shopper the quote was invalid.**
   - **Symptom:** 2 of 20 identical requests got 422 "quote is unavailable", although the order was placed.
   - **Cause:** the duplicate passed the early idempotency lookup before the original had committed, then found the quote already consumed.
   - **Fix:** before answering "quote unusable", checkout now reserves the idempotency key, which waits for the original transaction and replays its response (or answers 409 "in progress"). A genuine rejection still gets 422, and the key is freed.
   - **Tests:** `TestDuplicateCheckoutWithConsumedQuoteReplaysOriginal` and `TestUnusableQuoteWithoutOriginalIs422AndFreesTheKey`.
2. **A cancelled order could keep its stock reserved forever.**
   - **Cause:** when the cash-on-delivery authorization confirmed the hold just before the cancellation, inventory released only ACTIVE holds, so the CONFIRMED one stayed. It was found by the harness (an order CANCELLED while its reservation was CONFIRMED).
   - **Fix:** cancellation and failure now release ACTIVE and CONFIRMED holds. Shipped (FULFILLED) stock is never released.
   - **Test:** `TestCancellationReleasesConfirmedHold` fails on the old code.
   - **Repair:** the one leaked unit was released locally. For production, run this reconciliation query to list stuck holds:

     ```sql
     -- inventory DB: holds still CONFIRMED for orders that are CANCELLED (order IDs from the orders DB)
     SELECT order_id, product_id, quantity FROM reservations WHERE status='CONFIRMED' AND order_id = ANY($cancelled_order_ids);
     ```

## Heavy traffic (load generator inside the Compose network)

Docker Desktop's port forwarding refuses connections at around 500 concurrent clients, so `tests/load` now also runs on the Compose network. Use `-gateway http://gateway:8080`, with `ADMIN_GRANT_DATABASE_URL` set to identity-db.

| Browse concurrency | Total rps | Products p50 / p99 | Errors |
| --- | --- | --- | --- |
| 256 | 2,565 | 108 ms / 310 ms | 0 |
| 512 | 2,200 | 234 ms / 854 ms | 0 |
| 1,024 | 2,587 | 458 ms / 1.23 s | 0 |

That is about twice the throughput measured through the port forwarder (about 1,380 rps), with no errors even at 1,024 concurrent clients.

**Mixed run, 3 minutes:** 512 browse workers plus 600 shoppers placing 1,800 COD orders, with the full race suite running at the same time.

| Metric | Result |
| --- | --- |
| Browse | 1,246 rps combined, 0 errors (p99 2.0–2.6 s at full saturation) |
| Checkout | 1,800/1,800 accepted, p99 10 s |
| Database | 1,846 checkouts, exactly the accepted responses, so no ghost orders. 1,846 orders, one per checkout: 1,803 CONFIRMED and 43 FAILED. |
| Failed orders | All 43 failed for insufficient stock on the product the race suite had drained, including two-item orders that contained it |
| Stock invariants (all products) | Nothing negative; `reserved` equals the sum of ACTIVE and CONFIRMED reservations |
| Dead-letter queues | No new messages |

Under that load, the race suite's oversell scenario saw 0 of 40 confirmed, because the load run bought the last 5 units first. Stock still never went negative.

## Kafka CPU bursts (fixed)

The Compose healthcheck ran `kafka-topics.sh --list` every 5 s. Each run starts a JVM costing about 4.5 CPU-seconds, so roughly 90% of a core went to health checks, seen as bursts of up to 190%.

The check now probes every 3 s only while the broker starts (`start_interval`), so dependants still wait for a ready broker, and every 60 s after that. Idle Kafka CPU is now 4–13%.

## Navigation progress bar

A 3 px bar at the top of the window shows while a client-side navigation is in flight. It starts on internal link clicks and on search-box submits, and finishes when the route changes.

The browser E2E found that it initially never started for `next/link` clicks: Link calls `preventDefault()`, and the listener ran in the bubble phase. It now listens in the capture phase. The E2E clicks a real Link to the uncached search page and checks that the bar becomes active and then hides; 23/23 steps pass on three runs.

## Customer features added

| Feature | Change | Verified by |
| --- | --- | --- |
| Order history shows what was bought | `GET /v1/orders` and `/v1/orders/{id}` return `lines`: name, quantity, unit price and seller, recorded at order time, loaded in one query per page. The account cards show date, total, item thumbnails, item count and tracking; the order page lists items with the subtotal, shipping, discount, total and VAT breakdown. | `TestOrderListAndDetailIncludeLines` (Postgres), screenshots |
| Ratings on product cards | New `GET /v1/reviews/summary?productIds=…` returns the exact average and count of approved reviews, up to 100 products per call. The storefront batches every card on a page into one cached `/api/reviews/summary` request. The product page now uses the exact numbers (before, they came from the latest 50 reviews only). | `TestSummaryAveragesOnlyApprovedReviews`, `TestSummaryProductIDs`, screenshots |
| Price sorting | Price sort and the price range were disabled until a currency was chosen, although every result is in EUR. When results share one currency, the storefront now uses it automatically. | E2E: sorting "samsung" by price gives ascending prices |
| Malformed URLs | `/products/…` and `/merchants/…` with broken percent-encoding return 400 instead of 500. | curl |

| Review from a delivered order | Delivered orders show "Vlerëso produktet": a star-and-comment form per item, or its review status. | API: no reviewable products before delivery, both after the admin marks the order DELIVERED. UI: review submitted through the form shows "Në shqyrtim". |
| Buy again | "Blej përsëri" on order cards and the order page puts the items back in the cart at today's price, skipping and naming products no longer sold. | UI: TV and iMac back in the cart |
| Items on guest tracking | `/orders/track` lists the order's items and total. | — |

**Bug fixed: reviews counted any placed order as a verified purchase.** The reviews service made a product reviewable on `OrderPlaced`, so a customer whose order was cancelled could still post a "Blerje e verifikuar" review.
- **Fix:** it now records each order's products on `OrderPlaced` and makes them reviewable only on `OrderDelivered` (new consumer on the fulfilment topic), whichever event arrives first.
- **Test:** `TestPurchaseIsReviewableOnlyAfterDelivery` covers an undelivered order, a delivered order, delivery arriving before placement, and a redelivered event.
- **Operator note:** rows recorded under the old rule stay reviewable. A deployment should clear `verified_purchases` rows whose orders were never delivered, using the orders/fulfilment data.

**Kafka healthcheck follow-up:** with a 15 s timeout and 3 retries, three slow checks during image builds marked the broker unhealthy. That blocked `docker compose up` for its dependants and took the storefront down for a few minutes locally. The check now allows 30 s and 10 retries (about 10 minutes of tolerance); startup still probes every 3 s.

## Distributed tracing (new)

OpenTelemetry tracing across the gateway, the 20 Go services and the Kafka consumers, exported over OTLP/HTTP to Jaeger (`http://127.0.0.1:16686`).

- **One trace per order.** The trace ID equals the request's 32-hex correlation ID. The storefront proxy starts a W3C `traceparent` from it, the gateway propagates it to upstream services, and every Kafka consumer starts its span in that same trace from the event's `correlationId`. Searching Jaeger for an order's correlation ID shows the HTTP request and every saga step.
- **Opt-in export.** Export runs only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set (Compose sets it to `http://jaeger:4318`). Tests and runs without a collector export nothing.
- **Not traced:** health and metrics endpoints.
- **gRPC:** the checkout→pricing calls (`GetQuote`, `UseQuote`) have client and server spans. The trace context travels in gRPC metadata.
- **SQL:** every statement run inside a traced request or event gets a span named like `db INSERT outbox`. The span records the SQL text but never the arguments, which can hold personal data. Statements outside any trace (outbox relay polls, purges, health pings) get no span, so background polling does not flood Jaeger. Both instrumentations are written against the OpenTelemetry API already in use, with no new dependencies.
- **Sampling:** `TRACE_SAMPLE_RATIO` (0–1, default 1) keeps that fraction of orders. The decision is made from the trace ID, which every service derives from the same correlation ID, so an order is traced in every service or in none. The storefront proxy's "sampled" flag does not force sampling. Setting `OTEL_TRACES_SAMPLER` switches to the SDK's standard samplers.
- **Consumer spans nest under their producer.** Every event carries a W3C `traceparent` field: `contracts.NewEvent` takes the producing context. The consumer span becomes a child of the span that produced the event. When the producer ran in a different trace from the event's correlation ID, the consumer stays in the correlation's trace and links to the producer, so searching by correlation ID still finds every step. Events from older producers, without the field, start a root span in the correlation's trace. The batched consumer mode now creates spans too.

Verified against the Compose stack:

| Check | Result |
| --- | --- |
| Services reporting to Jaeger | 18 (all that handled traffic during the run) |
| COD order placed by the browser E2E | 1 trace, 65 spans across 14 services, 2 roots (the quote and checkout requests) nested up to 11 levels deep; before `traceparent` there were 61 roots: gateway, checkout, pricing, orders, inventory, fraud, payments, order-processing, fulfilment, invoicing, commissions, notifications, reviews, analytics |
| Errors in that trace | 0; quote to last consumer in about 500 ms |
| Same order with gRPC and SQL spans | 252 spans (183 SQL, 4 gRPC), still 2 roots; the pricing server spans nest under checkout's client calls |
| `TestTraceIDFromCorrelation`, `TestRootSpansJoinTheCorrelationTrace`, `TestConsumeSpanNestsUnderProducer`, `TestSamplerDecidesByTraceIDEverywhere`, `TestQueryTracerSpans`, `TestStatementName`, `TestUnaryTracingPropagatesTrace` | pass |

**Tracing cost under load.** 45 s mixed runs inside the Compose network: 256 browse workers plus 200 shoppers placing 600 COD orders. The 10% and 100% runs were warm and back to back.

| Export | Browse rps (total) | Products p50 / p99 | Errors |
| --- | --- | --- | --- |
| Off | 1,037 and 1,048 (two runs) | 198–214 ms / 1.18–1.32 s | 0 |
| `TRACE_SAMPLE_RATIO=0.1` | 1,119 | 175 ms / 1.34 s | 0 |
| `TRACE_SAMPLE_RATIO=1`, with SQL spans | 656 | 312 ms / 1.76 s | 0 |

At 10% sampling the cost is within run-to-run noise. Tracing every request, with a span per SQL statement, costs about a third of browse throughput at saturation on this shared host, where Jaeger competes for the same CPUs. Compose keeps 1 so that every local request can be inspected. **Production and load tests should use about 0.1 or lower.** Saga latency is not compared here; see "Order confirmation latency" below.



## Order confirmation latency (investigated)

Mixed load runs had reported checkout→CONFIRMED p50 of 17–35 s. That looked like latency growing with data. It wasn't.

- **Not growth.** Across six runs the p50 went 21.8 → 16.7 → 28.5 → 34.9 → 19.3 → 26.6 s: it dropped back after the worst run.
- **Burst, not steady load.** The harness started every shopper at once, so 600 checkouts arrived within 7–10 s (83/s at peak). The "13 orders/s" in the table was an average over the whole run. Traces showed that all the waiting is in the orders service's consumers (CheckoutStarted, ReservationMade, ReservationConfirmed: 6–8 s each), queued behind the burst. A checkout that arrived after the burst waited 0.0 s. Each orders partition handles its messages one at a time at 65–134 ms, almost all of it SQL time on orders-db, which writes the most per order. That is about 40 orders/s across 6 partitions.
- **Harness bug fixed.** A shopper only started timing its orders after placing all of them, so its own wait between orders was counted as saga time. Each order is now tracked from the moment it is accepted. `-rate N` paces checkouts at N/s across all shoppers. The default is still the burst.

| Checkout arrival (`tests/load -scenario checkout`) | Saga p50 / p99 | Checkout p99 |
| --- | --- | --- |
| Steady 10/s | 1.0 s / 1.0 s | 50 ms |
| Steady 20/s | 1.0 s / 2.1 s | 151 ms |
| Steady 40/s | 7.0 s / 10.8 s | 715 ms |
| Burst, 83/s for 7 s | 18.3 s / 22.9 s | 2.9 s |

Saga times are measured by polling every second, so 1.0 s means "confirmed by the first poll". **Up to about 20 orders/s, orders confirm within a second.** Queueing starts around 30–40 orders/s.

**What sets the 30–40 orders/s ceiling: this machine, not the orders code.** Investigated before changing anything. Raising partitions cannot be undone on existing topics, and more workers only add concurrency.

- **Harness polling ruled out.** Shoppers polling `GET /v1/orders` every second versus every 10 s, in interleaved runs at 40/s, made no consistent difference: orders consumer wait p50 was 1,368 vs 439 ms, then 567 vs 775 ms.
- **No component saturated.** CPU sampled during 40/s traffic, after setup, with a prebuilt load generator:
  - The orders service used 44% of one core and orders-db 41%.
  - All containers together used 574% of 800%: services 287%, databases 218%, Jaeger 33%, Kafka 22%. Docker Desktop's own overhead comes on top.
- **Disk sync is fast in isolation.** `pg_test_fsync` measures about 1 ms per sync (fdatasync, 930 µs) when the machine is quiet.
- **Commits are slow under load.** Orders-db commits take about 20 ms, because roughly 18 Postgres instances, Kafka, Jaeger and 20 services share one virtual disk and 8 vCPUs. Orders commits most often (6 transactions per order), so its queues fill first.
- **Variance.** Identical 40/s runs varied from 7 s to 37 s saga p50.

No change was made. A meaningful capacity figure needs production-like hardware: separate database hosts and the load generator off the box. On this machine, tune and compare at 10–20 orders/s, where results are stable.

**Measurement notes:**
- `go run ./tests/load` compiles first and uses about 4 cores for several seconds; build it once for repeated runs (`GOOS=linux go build -o loadgen ./tests/load`).
- Setup registers every customer with Argon2 password hashing: about 23 s and 2 cores for 300 customers. Sample resource use only after the `setup:` lines.

**Email delivery.** Notifications sent at most 20 emails per 3 s, one SMTP session at a time, so a burst left thousands of order emails queued for minutes or hours.
- The sender now keeps draining while batches come back full.
- It sends over parallel SMTP sessions (`EMAIL_DELIVERY_CONCURRENCY`, default 4; mail providers limit parallel connections).
- It stops cleanly on shutdown.
- The lease-recovery check that ran before every batch scanned the whole table; it now has an index.
- Against the configured external SMTP server, throughput rose from about 1.1 to 2.4 emails/s with 4 sessions, limited by the provider.
- Test: `TestDeliveryDrainsBacklogConcurrently` (75 emails, fake SMTP server, peak concurrency bounded, rejected recipient retried later).

**Mail to reserved test domains is skipped.** Load tests place real orders whose emails go to `load@example.test`. Before this change, notifications sent them through whatever `SMTP_HOST` was configured: about 58,000 undeliverable emails went through the configured external provider during testing. Recipients in domains reserved for testing and documentation are now recorded as `SKIPPED` and never handed to SMTP. Those domains are the `.test`, `.example`, `.invalid` and `.localhost` TLDs and `example.com/net/org` (RFC 2606, RFC 6761). After deployment, the 6,193 queued load-test emails moved to `SKIPPED` and none were sent. Tests: `TestReservedDomain`, plus skipped recipients in `TestDeliveryDrainsBacklogConcurrently`, which also checks they never reach the SMTP server.

**Also found, fixed later (no effect on the saga):** the outbox purge and two orders metrics scanned whole tables. See "Whole-table queries" below.

## Search cards served from the index

The storefront filled in search and category results with per-result catalog lookups (`enrichSearchItems`), because the index lacked display fields. Images had since moved into the index, so the lookup ran only for imageless items. That left a silent gap: compare-at prices (the discount badge) and delivery estimates were never filled for items that had images. Search cards would drop a discount that the product page shows.

- `ProductPublished` now carries `compareAtPriceMinor`; it already carried the delivery estimates.
- The search index stores `compare_at_price_minor` and both delivery estimates (migration `003_card_fields`). Search and suggestions return them.
- The indexer moved into `indexPublished`, so it can be tested directly.
- `enrichSearchItems` is gone. `/api/search` and the search and category pages pass results through unchanged, so no catalog calls are made per result.
- Test: `TestIndexCarriesCardFields`. Search and suggestions return image, compare-at price and delivery estimate, and a republish without a compare-at price clears it.
- **Effect today:** none visible. None of the 49 demo products has a compare-at price or delivery estimate, and all have images, so no lookups were being made. This matters once sellers set discounts.
- **Operator note:** rows indexed before this change have no compare-at or delivery values until their product is published again.

## Whole-table queries (fixed)

Background queries that read whole tables, so their cost grew with data:

| Query | Before | After |
| --- | --- | --- |
| Outbox purge (all 16 services with an outbox, every 10 min) | full scan: 97 ms idle, 981 ms average under load, at 82k rows | `outbox_published_idx` (partial, published rows): 0.04 ms |
| `orders_created_last_hour` (denominator of the failure-ratio alert) | walked the whole customer index: 3.4 ms | `orders_created_idx`: 0.07 ms |
| `orders_by_status`, now `orders_open_by_status` | full scan on every scrape: 29 ms at 27k orders | counts only orders not yet final (pending states, CONFIRMED, REFUND_REQUESTED) |

- **Outbox size:** the outbox keeps `OUTBOX_RETENTION_HOURS` (72) of history, so it is bounded by traffic, not small. At about 60 events/s it holds roughly 15 million rows, which the purge used to read in full every 10 minutes.
- **Large existing tables:** build the index with `CREATE INDEX CONCURRENTLY outbox_published_idx ...` first; the migration's `IF NOT EXISTS` then does nothing.
- **Why the status gauge was cut down:** counting every order by status is always proportional to the table. Exact constant-cost counts would need per-status counter rows, which every order transition would contend on. Completed outcomes (PAID, FAILED, CANCELLED, REFUNDED) only grow, nothing reads that gauge (no alert or dashboard), and their rates are the `*_last_hour` gauges. So the renamed gauge counts open orders only.
- **Local data caveat:** locally the open-orders gauge still scans, because 26,977 of 27,307 orders are CONFIRMED. Load-test orders are never delivered. With a real lifecycle, CONFIRMED orders move on within days and the open set stays small.
- **Migrations:** 17 new ones, applied on the Compose stack. The integration suite applies every migration twice per service.

## Vulnerability scan (govulncheck)

`govulncheck` v1.10.0, vulnerability database of 2026-11-24, symbol-level scan of the whole module.

| Built with | Result |
| --- | --- |
| Go 1.27.1 (this machine's toolchain) | 13 reachable standard-library vulnerabilities, all fixed in Go 1.27.2–1.27.4: `net/http` and its HTTP/2 package (including GO-2026-6859, an HTTP/1 server crash, fixed in 1.27.4), `crypto/tls`, `crypto/x509`, `net/textproto`, `html/template`. Two more in imported packages are not reachable. No third-party module findings. |
| Go 1.27.4 (what `golang:1.27-alpine` resolved to locally) | **No vulnerabilities found** |

The images were clean, but only because the cached floating `golang:1.27-alpine` happened to be 1.27.4. Now Go 1.27.4 is required:

- `go.mod` declares `go 1.27.4`. Older toolchains either switch to 1.27.4 (`GOTOOLCHAIN=auto`, as happened here) or refuse to build. The official images set `GOTOOLCHAIN=local`, so they refuse rather than ship a vulnerable binary.
- All 20 Dockerfiles and the CI key-generation step use `golang:1.27.4-alpine`. CI's `setup-go` reads the version from `go.mod`.
- Race and integration tests run in `golang:1.27.4`.
- After the change, govulncheck on this machine also reports **No vulnerabilities found**, and all 20 rebuilt service binaries report `go1.27.4` (`go version` on each). CI keeps running govulncheck on every push.
- **Rebuild note:** changing the base image invalidates every build cache. Building all 20 images in parallel twice crashed Docker Desktop's builder (`error reading from server: EOF`); building four at a time worked.

## Wishlist ("Lista e dëshirave")

The wishlist already existed:
- a ♡ on product cards and the product page;
- an account tab with a count badge, price, seller and add-to-cart per item, and handling for products no longer sold;
- server storage in the cart service, with a 100-item limit;
- a header link.

Its only tests were two unit tests of input checks.

**Bug fixed: a guest's ♡ was lost at sign-in.** A guest tapping ♡ went to `/login?next=/account#te-ruajtura`. After signing in they landed on an empty wishlist: the product they tapped was never saved.
- The guest ♡ now remembers the product in `localStorage`. That survives email verification opened in another tab, and the entry expires after 30 minutes.
- It sends the guest to sign in with `next` set to the page they were on, including any search query.
- Once signed in, the favorites provider saves the product and confirms with a toast linking to the list. It does nothing extra if the product is already saved, and says so if the product is no longer sold.
- Ctrl/middle-click still opens sign-in in a new tab.

**Tests added:**
- `TestWishlistLifecycle` (Postgres):
  - saving is idempotent and per customer;
  - the list is newest first;
  - a bulk save skips duplicates;
  - removal persists;
  - guests get 401.
- `TestWishlistLimitHoldsUnderConcurrentSaves`: with 99 saved, 20 different products saved at once give exactly one 200 and nineteen 409s, leaving exactly 100. Re-saving an existing product in a full list still succeeds.
- Browser E2E, signed-in wishlist journey:
  - a guest's ♡ leads to sign-in with the right `next`;
  - after signing in through the real form, the shopper is back on the product with it saved;
  - the account list shows it and adds it to the cart;
  - removing it empties the list, and it stays removed after a real reload.

  The journey creates a verified customer through the gateway, which needs `IDENTITY_DEV_EXPOSE_TOKENS=true`. E2E now has 28 steps.
- `E2E_VERBOSE=1` reports waits over 2 s. It found a 30 s stall caused by the test itself: navigating to the same URL with only a hash change fires no load event, and `go()` waits up to 30 s for one.

## Coupons: uses returned on failed orders, per-customer limit

Coupons already existed:
- admin create, list and deactivate;
- percent or fixed amount, minimum order, start and end dates, a total use limit;
- a checkout code field;
- a race scenario with 25 shoppers on a 3-use code.

Two gaps were fixed.

**Bug fixed: failed and cancelled orders used up coupons.** A use is counted when checkout consumes the quote, before inventory, fraud and payment run. When the order then failed or the customer cancelled, the use stayed spent. A "first 100 orders" code ran out on orders that never happened, and the shopper could not try again.
- Every redemption is now a row in `coupon_redemptions` (migration `005_coupon_redemptions`).
- `OrderPlaced` carries the `quoteId` (additive). Pricing consumes `commerce.orders.v1`: `OrderPlaced` links the order to its redemption, and `OrderFailed` or `OrderCancelled` returns the use (`released_at`, with the reason).
- A use is returned exactly once: events are de-duplicated, and a redemption is released once even if both a failure and a cancellation arrive. Events of one order share a partition key, so `OrderPlaced` always comes first.
- Refunds after delivery keep the use.
- Redemptions made before this change have no row and are never returned.

**New: per-customer limit (`maxPerCustomer`).** For example, WELCOME10 once per customer.
- Checked at quote time, for immediate feedback, and enforced at checkout while the coupon row is locked by the redemption update. Concurrent checkouts of one code are serialized, so the count is exact.
- It counts the customer's standing uses, so a failed order frees the customer's use too.
- Guest customer IDs are derived per checkout, so a limit cannot hold for guests. Coupons with a per-customer limit ask guests to sign in.
- The admin form has the new field, and every field in that form now has an accessible name.

**Shopper-facing messages:**
- Pricing's coupon errors were shown to shoppers in English. They are now Albanian (`coupon-messages.ts`).
- Checkout passes coupon refusal reasons on, instead of the generic "quote could not be consumed".

**Tests:**
- `TestCouponUseReturnedWhenOrderFailsOrIsCancelled`: a use is returned once; redelivered and duplicate endings change nothing; orders without a coupon and confirmed orders keep their uses; the returned use can be quoted again.
- `TestCouponPerCustomerLimit`: guests are refused; a second use is refused; another customer is unaffected; a failure frees the use.
- `TestCouponPerCustomerLimitHoldsUnderConcurrentCheckouts`: 10 quotes from one customer, all checked out at once, give exactly 1 accepted and 9 refused.
- `TestQuoteRefusalPassesOnlyCouponReasons`, plus web unit tests for the messages.
- Live race scenario `coupon-return`, against the Compose stack, through the whole event chain:
  - a one-use coupon on an out-of-stock order is returned within seconds (`OrderFailed: insufficient stock`);
  - the next shopper can quote with it;
  - a once-per-customer coupon refuses the same customer's second use.
- The existing `coupon` scenario still passes: 3 of 25 accepted, 3 redemptions.

## Shipping notifications: signed tracking links for guests

Order emails were already sent for every step: placed (with items), confirmed, paid, dispatched (with courier and tracking number), delivered, cancelled, failed and refunded.

**Gap fixed: every email linked to `/account`.** Guests have no account. Guest tracking needs the order key, which exists only in the browser that placed the order, so a guest reading the email on their phone could not open their order.
- Guest emails now link to `/orders/track?t=<token>`. Customers with an account keep the account link. Emails affected: placed, confirmed, paid, cancelled, failed, dispatched, delivered and refunded. Invoice emails are covered in the next section.
- **How the token works:** it carries the order ID and an expiry, signed with HMAC-SHA256 under `ORDER_TRACKING_SECRET` (`platform/ordertracking`). It lasts 90 days, which covers delivery and the return window.
- **Signing and checking:** the secret must be at least 32 characters. Without it, emails fall back to the account link and the endpoint answers 404.
- **What the link opens:** `GET /v1/order-tracking` (orders, through the gateway) returns that one order read-only: status, lines and total, with no customer ID, contact details or address, and `Cache-Control: no-store`. An invalid, tampered, expired or unknown link answers 404.
- **Storefront:** `/api/orders/track` checks the token's shape before calling the gateway. The tracking page opens the order straight from the link and refreshes through it. A bad link gets an Albanian message pointing to the reference/key form and the account. The site's `strict-origin-when-cross-origin` referrer policy keeps the token from leaking to other sites.
- `order_contacts` now stores the customer ID (migration `005_contact_customer`), so later emails know whether the order was a guest's. Contacts stored before this change get the account link.

**Tests:**
- `platform/ordertracking`: sign and verify, rejection at expiry, another order's payload with this signature, another secret, a cut signature, malformed and oversized tokens, a short secret.
- `TestOrderTrackingLink` (integration): a valid link returns the order without the customer and with no-store; tampered, foreign, expired, unknown, payload-only and empty links, and a missing secret, return 404.
- `TestOrderURL`: no secret gives the account link; an account customer gets the account link; a guest gets a link that verifies to the order.
- **Live:**
  - the E2E's two guest orders got tracking links in their placed and confirmed emails, and the smoke test's account orders kept account links;
  - the link from the email opened the order in a browser with no saved order key;
  - a tampered link showed the Albanian error and no order;
  - the API answered 200 with no customer field, and 404 when tampered.
- Full race and integration suite, smoke and all 28 E2E steps pass.

## Invoices and credit notes for guests

**Gap fixed: guests could not download their invoices.** Invoice and credit note emails (sent by invoicing) said "sign in to download" and linked to `/account`.
- **Documents links:** guest invoice and credit note emails now carry a *documents* link, a tracking link whose signed payload adds `|documents`. It opens the same tracking page, which then lists the order's issued invoices and credit notes with a PDF download for each.
- **Refund email:** the refund email from notifications names the credit note, so it now sends a documents link too.
- **Plain links stay limited:** the plain tracking link in the other order emails still shows only status and items. Invoices carry the buyer's name and address, so a forwarded "where is my order" link does not reveal them.
- **Scope checks:**
  - the scope is inside the signature, so it cannot be added to a plain link;
  - orders accepts both kinds;
  - invoicing accepts only documents links (`GET /v1/invoice-documents`, `GET /v1/invoice-documents/{id}/pdf`) and serves only issued documents of the order the link names;
  - anything else answers 404, with `Cache-Control: no-store`.
- Customers with an account keep the account link and its existing wording. Invoicing now needs `ORDER_TRACKING_SECRET` too; without it, invoice emails keep the account link.
- **Deploy order:** orders must be updated before invoicing and notifications start sending documents links. An older orders service rejects the new payload, so the tracking page would show "invalid link". This was seen live before orders was rebuilt.
- **Lifetime:** like tracking links, documents links last 90 days. After that a guest needs support to get a copy (or, from the next section, to request a return).

**Tests:**
- `TestDocumentsScope`:
  - a documents link also tracks;
  - a plain link never downloads documents;
  - adding the scope to a plain link's payload fails;
  - expired links and unknown scopes are rejected.
- `TestGuestDocumentLinks` (integration):
  - guest invoice and credit note emails carry a documents link for the order, and the account customer's email keeps the account link;
  - the list shows exactly the order's two invoices and two credit notes, since a partial refund is split across both issuers;
  - the PDF downloads;
  - another order's invoice through this link, a plain link, an expired link, another secret, a bare payload, an empty link and a missing secret all return 404.
- `TestOrderURL`: order emails get plain links, and the refund email gets a documents link.
- **Live:**
  - an E2E guest COD order was dispatched and delivered, which made it paid and invoiced;
  - its invoice email carried a documents link and no account link;
  - through the web proxy, the list returned the order's invoice and the PDF downloaded (`%PDF`);
  - the plain link from the same order's confirmation email got 404 from the documents endpoint;
  - in the browser, the page showed "Faturat dhe notat e kreditit" with the invoice and a working PDF link.
- Full race and integration suite, smoke and all 28 E2E steps pass.

## Returns for guests

**Gap fixed: guests could not request a return.** `POST /v1/returns` needs a signed-in customer. The delivered email told every customer to request the return "nga llogaria jote", which guests do not have.
- **Endpoints:** fulfilment has `GET` and `POST /v1/return-links?t=<documents link>`.
  - `GET` answers whether the order is delivered, plus its latest return request.
  - `POST` opens a return request for the link's order, as the guest who placed it (the shipments' customer ID).
  - An order ID in the request body is ignored.
- **Same checks as signed-in customers:** the order must be delivered, the reason must be one of the five codes, details are at most 1,000 characters, and only one active request per order is allowed. Both paths share `requestReturn`.
- **Operators:** guest requests land in the same `return_requests` table and admin queue, with no change to review, receipt or refund.
- **Who can request:** only documents links can (see the previous section). A forwarded plain tracking link cannot.
- **Delivered email:** for guests it now carries a documents link, worded "Faturat dhe kërkesa për kthim". Account customers keep the account wording.
- **Tracking page:** for a documents link and a delivered order, it shows "Kërko kthim" with the reason and details form, or the request's status once one exists.
- **Bug fixed in passing:** the account pages did not know the `RECEIVED` return status. The order page showed a received return as "u refuzua", and the returns list showed no status. Reasons and statuses now come from one module, `return-requests.ts`, and `RECEIVED` reads "Produkti u pranua".
- **Return window:** the delivered email promises 14 days. This was not enforced at first; see the next section.

**Tests:**
- `TestGuestReturnLinks` (integration):
  - not delivered: the status says so and a request answers 409;
  - after delivery: an unknown reason is refused, and a request with another order's ID in the body is stored for the link's order, under the guest, with the reason normalised and the details trimmed;
  - a second active request answers 409, and the status shows the request without the customer ID;
  - plain, expired, other-secret, unknown-order and empty links, and a missing secret, answer 404;
  - the signed-in path still refuses another customer's order and accepts the owner's.
- `TestDeliveredText`: guests get a documents link and no account wording; account customers get the account link.
- Web: `return-requests.test.mts` (all four statuses labelled), typecheck and lint clean, 23 unit tests.
- **Live:**
  - a fresh E2E guest order was delivered, and its delivered email carried the return link and no account link;
  - in the browser, the form was filled and sent, and the page showed "Në shqyrtim";
  - after a reload the status stayed, and the row is stored under the guest with status `REQUESTED`.
- Full race and integration suite (31 packages), smoke (including its signed-in return steps) and all 28 E2E steps pass.

## 14-day return window (enforced)

**Bug fixed: the 14-day promise was not enforced.** The delivered email says "Ke 14 ditë për të kërkuar kthim", but a return could be requested any time after delivery. Fulfilment did not even record when a shipment was delivered: delivery only overwrote `updated_at`.
- **Delivery time:** `shipments.delivered_at` (migration `004_shipment_delivered_at`) is set when a shipment becomes DELIVERED. Existing delivered shipments are backfilled from `updated_at`; DELIVERED is final, so that is their delivery time. Live, all 45 delivered shipments were backfilled.
- **The rule:** a return can be requested until 14 days after the order's last delivered shipment, so a multi-seller order counts from the last parcel.
- **Who it applies to:** both paths share `requestReturn`, so signed-in customers and guest links are refused alike after the deadline, with 409 "the return window has closed".
- **Showing the deadline:** customer fulfilment records and the guest return view carry `returnBy`.
  - The account order page and the tracking page show "Mund të kërkosh kthim deri më …" above the form.
  - After the deadline, both show "Afati 14-ditor për kthim mbaroi më …" instead of the form.
  - A refusal reads "Afati 14-ditor për kthim ka kaluar." (`return-requests.ts`).
- **Unchanged:** requests made before the deadline stay valid, and operator review, receipt and refund are untouched.

**Tests:**
- `TestReturnWindow` (integration):
  - delivered 15 days ago: refused for a signed-in customer and through a guest link, and the guest view shows a `returnBy` one day in the past;
  - delivered 13 days ago: accepted;
  - a two-seller order delivered through the normal status updates records both delivery times;
  - with one parcel 20 days ago and the other 2 days ago, `returnBy` is 12 days ahead and a return is accepted.
- Web: deadline open and closed at `returnBy`, missing and invalid deadlines, and the refusal message (25 unit tests).
- **Live:**
  - a newly delivered guest order showed "Mund të kërkosh kthim deri më 16.12.2026, 18:52" with the form;
  - after its delivery time was moved back 15 days in the local database, the page showed "Afati 14-ditor për kthim mbaroi më 01.12.2026, 18:53" without the form, and a direct request got 409 "the return window has closed".
  - The account page's deadline text was not checked in the browser; it uses the same helper and field.
- Full race and integration suite (31 packages), smoke and all 28 E2E steps pass.

## Return emails

**Gap fixed: returns sent no email.** Nothing was sent when a customer requested a return, when an operator approved or rejected it, or when the goods arrived back. Customers, and especially guests, had to keep reopening the page to learn the outcome.
- **New events:** fulfilment publishes `ReturnRequested` when a request is opened (signed in or by guest link) and `ReturnDecided` when an operator approves or rejects it. The data is `ReturnStatusData`: return, order, customer, status, reason and the operator's note.
  - Both are queued in the same transaction as the change.
  - They are keyed by order, so they stay in order with the order's other fulfilment events.
  - The review endpoint now runs in a transaction for this.
  - The four other consumers of `commerce.fulfilment.v1` ignore event types they do not handle; checked.
- **Emails from notifications** (`returns.go`):
  - **Request received:** the reason, and a note that review comes first and the refund is not automatic.
  - **Approved:** the operator's note if any, and that the refund follows once the product arrives and is checked.
  - **Rejected:** the operator's note (required for rejections) and the support address.
  - **Goods received:** that the refund is being prepared. The existing refund email follows when it is paid.
- **Links:** guests get their documents link, so the page shows the request's status; account customers get the account link. Each email is sent once per event (de-duplicated by event ID).
- **Not covered:** the approval email does not say how to send the product back, because there is no defined process in the system to describe. Operators can put instructions in the approval note, which the email includes.

**Tests:**
- `TestReturnEmails`:
  - subjects and texts for all four emails, with the reason label and the trimmed note;
  - no note line when there is no note;
  - a guest link that verifies as a documents link for the order, and the account link for account customers;
  - nothing sent for an undecided status or an unrelated event.
- `TestReturnStatusEvents` (integration):
  - a refused request queues nothing;
  - guest and signed-in requests each queue one `ReturnRequested` with the right data and key;
  - a rejection queues one `ReturnDecided` with the trimmed note;
  - a second decision (409) and a rejection without a note (400) queue nothing more.
- **Live:** a fresh delivered guest order went through the whole flow.
  - The return was requested through the link in the delivered email.
  - An admin approved it with a note and recorded the goods as received.
  - Each step produced its email with the guest's documents link and no account link.
  - The last link opened the page showing "Produkti u pranua", the reason, the details and the operator's note.
- Full race and integration suite (31 packages), smoke and all 28 E2E steps pass.

## Open items

- **Load generator on the test host:** stress numbers past about 1,400 rps are limited by the shared 8-vCPU host and Docker Desktop's port forwarding, not by the services. A meaningful capacity test needs the load generator on separate hardware.

## Security review: sign-in-free order links

**Scope:** everything a signed order link reaches without signing in:
- order tracking (`/v1/order-tracking`);
- invoice and credit note downloads (`/v1/invoice-documents`);
- return status and requests (`/v1/return-links`);
- the storefront routes in front of them, and the shared `ORDER_TRACKING_SECRET`.

| # | Finding | Severity | Status |
|---|---|---|---|
| 1 | Working link tokens were stored in traces | Medium | **Fixed** |
| 2 | The public example secret is not refused in production | Low (deployment) | **Fixed** for every secret (next section) |
| 3 | A single link cannot be revoked; rotating the secret ends all links | Low | Accepted |
| 4 | Stored email bodies contain working links | Low | Accepted |
| 5 | The link stays in the browser's history | Info | Accepted |

**1. Tokens in traces (fixed).** The gateway's client spans recorded `url.full`, including the query string. Every proxied call through a link therefore put a working token into Jaeger, where anyone who can read traces could open the order, download its invoices (name and address) and file a return.
- Live, Jaeger held 38 such spans from this session's tests.
- The same applied to OAuth `code`/`state` on the identity callback.
- Server spans record only the path. There are no access logs with URLs, and the storefront does not log URLs.
- **Fix:** `TracingTransport` overwrites `url.full` on the client span, keeping parameter names and replacing every value with `REDACTED`. All values are redacted, not a list of keys, so new parameters are covered too.
- **Tests:** `TestTracingTransportRedactsQueryValues` checks that the upstream still receives the query unchanged, that the span shows `?limit=REDACTED&t=REDACTED`, and that URLs without a query are untouched.
- **Live:** after the gateway rebuild, the tracking, documents and return-status calls show `t=REDACTED` in Jaeger.
- **Cleanup:** spans recorded before the fix stay in the local in-memory Jaeger until it restarts. The branch was never deployed.

**2. Example secret.** `.env.example` ships `ORDER_TRACKING_SECRET=development-only-…`. A deployment that copied it would let anyone sign links for any order ID. The same holds for every other example secret (`AUTH_GATEWAY_SECRET`, `PAYMENT_WEBHOOK_SECRET`, …), and none is guarded today. The fitting fix is project-wide: refuse `development-only` values when `APP_PUBLIC_URL` is https.

**3. Revocation.** A leaked link works until it expires (90 days). The only revocation is rotating the secret, which ends every guest link at once; there is no second key for a gradual rotation.

**4. Email bodies.** `notifications.email_deliveries.body` keeps each email, link included, so read access to that database grants the linked orders. This is equivalent to access to the mailbox the link was sent to.

**5. Browser history.** The link stays in the address bar and history. Removing it from the URL would break reloading and bookmarking the page.

**Checked, nothing found:**
- **Signature checks:** HMAC-SHA256 with domain separation (`shopclass:order-tracking:v1:`). The comparison takes the same time whatever the input (`hmac.Equal`). Token and order-ID lengths are bounded, and the secret must be at least 32 characters.
- **Scope:** the scope is inside the signature. A plain link cannot download documents or file returns; there are tests for both.
- **What each route reveals:**
  - tracking: status, items and total, with no customer ID, contact details or address;
  - documents: only issued documents of the linked order, and a PDF only if it belongs to that order;
  - returns: no customer or operator IDs. The order comes from the link, never from the request body.
- **Caching and referrer:** every response is `no-store`. The storefront checks the token's shape before proxying and sends no cookies. `Referrer-Policy: strict-origin-when-cross-origin` keeps the link from going to other sites.
- **Abuse:** these routes have no gateway rate limit. A token cannot be guessed, and invalid tokens are rejected before any database access. Return requests need a documents link, allow one active request per order, and are limited to 14 days after delivery and to 16 KiB bodies.

## Published development secrets refused in production

**Fix for review finding 2, for every secret.** `.env.example` holds the following development values, all public:
- `development-only-…` placeholders: database and Redis passwords (also inside the database and Redis URLs), the gateway secret, the password pepper, the payment webhook secret, the order link secret and the metrics token;
- the development principal key pair;
- compose's own `METRICS_TOKEN` fallback, `local-metrics-token`.

Only the gateway's signing key was refused in production. A deployment that kept any other value handed it to anyone who has read the repository: forging order links or principal tokens, signing webhooks, reading the metrics endpoint.
- **The guard:** every service's `main` now starts with `httpx.RefuseDevelopmentSecrets()`, before migrations or connections. When `APP_PUBLIC_URL` is https, the service refuses to start if any variable in its environment contains `development-only` or equals a published value.
  - The check covers the whole environment, so a secret added later is covered without changes.
  - The error names the variables, never their values.
- **Production signal:** the same one the gateway already used for its key. `APP_PUBLIC_URL` is now in the shared compose block (`x-metrics-env`), so all 21 services that use it see it, not only the five that had it.
- **Local development is unaffected:** on http, nothing is refused.
- **Documentation:** the published verify key is now a constant (`principal.DevelopmentVerifyKey`) next to the seed, and `.env.example` says at the top that its values block a production start.

**Tests:**
- `TestDevelopmentSecrets`:
  - on https, each kind is flagged: a marker, a mixed-case marker in a database URL, the metrics fallback, and both principal keys;
  - real values and non-secrets are not;
  - nothing is flagged on http, empty or blank `APP_PUBLIC_URL`, and an uppercase `HTTPS` counts as production.
- `TestEnvExamplePlaceholdersAreRecognised` reads `.env.example` and fails if any secret-like variable (secret, password, pepper, token, key, database or Redis URL) has a value the guard would let through on https. A new placeholder must stay recognisable.
- **Live**, all 20 images rebuilt:
  - `docker compose run orders` with `APP_PUBLIC_URL=https://…` and this machine's environment exited at once with "refusing to start: DATABASE_URL, METRICS_TOKEN hold published development values". No values were printed.
  - With those two replaced by non-development values, the guard passed, and the service then stopped at the database login, as expected for an invented password.
  - The normal http stack starts as before.
- Full race and integration suite (32 packages), smoke and all 28 E2E steps pass.

## Storefront without UI libraries (stage 1 of removing Tailwind)

The storefront's own pages and components already were our code, but they leaned on six runtime UI libraries, and six more Radix packages were installed but never imported. Those are now our own code. The runtime dependencies are `next`, `react` and `react-dom`, plus `tailwind-merge` until Tailwind itself goes in stage 3. 56 packages left `node_modules`.

| Was | Now |
| --- | --- |
| `lucide-react` (66 icons in 34 files) | `components/icons.tsx`: the same drawings as plain SVG components, generated once from the icons in use, with Lucide's ISC notice kept. Unlabelled icons are `aria-hidden` as before. |
| `@radix-ui/react-dialog` (mobile menu, mobile filters) | `components/ui/sheet.tsx` on the native `<dialog>` and `showModal()`: focus stays inside, the page behind is inert, Escape closes and focus returns to the trigger. We added the backdrop click, a page scroll lock and `aria-haspopup`/`aria-expanded` on the trigger. |
| `@radix-ui/react-accordion` (mobile menu departments) | `<details>`/`<summary>` sharing a `name`: one department open at a time, natively. |
| `embla-carousel-react` (home shelves) | Native horizontal scrolling with CSS scroll-snap. Swipe and trackpad come from the browser; the arrows step one slide, and their state follows the scroll position. Unused dot and auto-height options were dropped. |
| `sonner` (5 toast calls) | `components/toast.tsx`, same `toast.success` / `toast.error` API. Screen readers hear toasts through two hidden live regions that hold only text (polite and assertive). The visible toasts, which hold buttons, are not live, so the E2E exception for the old library is gone. They pause on hover or focus and close after 3.5 s. |
| `class-variance-authority`, `clsx` | `variants()` and `cn()` in `lib/cn.ts`, with unit tests. |
| `@fontsource-variable/inter` | Two `@font-face` rules in `globals.css`. The Latin and Latin Extended files (enough for Albanian) and the OFL licence are in `public/fonts/`. |

**Found and fixed while testing:**
- The closed dialog's `aria-labelledby` pointed at a title that rendered only when open, so the header now always renders.
- The carousel arrows first moved 12 px instead of a slide, from measuring with `offsetLeft` inside a negatively offset track. They also stayed disabled when no frames were drawn. Slides are now measured with `getBoundingClientRect`, and the arrows set their state from the destination.
- The E2E's `aria-describedby` check split IDs on the letter "s" (an escaping slip in the template string) and now splits on whitespace.

**Tests:**
- **Live, at 375 px, the mobile menu:**
  - it opens as a modal with focus inside, the page inert and scroll locked;
  - opening a second department closes the first;
  - Escape closes it and returns focus to "Hap menynë" with `aria-expanded="false"`.
- **Live, the filter sheet:** it opens at the bottom and closes on a backdrop click.
- **Live, at 1440 px, the carousel:** the arrows step 0 → 242 → 483 and back to 0, "previous" enables and disables, and "next" disables at the end.
- **Live, add to cart:** the toast shows the title, the product and "Shiko shportën", it is announced through the polite region, and it closes after 3.5 s.
- **Live, the font:** Inter loads from `/fonts/` (200) and renders Albanian letters.
- Typecheck, lint, 27 web unit tests and all 30 E2E steps pass.

## Accessibility pass: pages added since the redesign

**Scope:**
- the guest tracking page in every state: lookup form, order, invoices, return form, open and closed deadline, request status, invalid link;
- the account order page's return panel.

**Method:** the browser's accessibility tree, keyboard only, at desktop and 375 px, and measured contrast. No new packages.

**Fixed:**
- **Order panel was one big live region.** The whole order, with its download links, return form and buttons, was `role="status"`, so any change re-read all of it.
  - It is now a section titled by an **h2 "Porosia #…"**, with "Faturat dhe notat e kreditit" and "Kërko kthim" as h3s beneath it. Before, the order had no heading and those two were h2s.
  - A short hidden status line announces the result instead, e.g. "Porosia #2DE7DE20: U pagua.".
- **Field hints were not read.** `Field` rendered hints and errors without linking them to the field. This applied to every hinted field: the order key, the checkout email and phone, and the account-deletion password.
  - `Field` now gives them ids and adds `aria-describedby`, plus `aria-invalid` with an error, to a direct child.
  - Fields wrapped with other controls use `fieldHintId`, as the order key now does.
- **Focus was lost after sending a return.** The form, and the focused button with it, was replaced by the request's status, so focus fell to the page.
  - On both the tracking page and the account order page, focus now moves to the new status.
  - Checked by keyboard: reason by arrow key, Tab, Enter, and focus lands on "Në shqyrtim · Artikulli është dëmtuar · …".
- **Copy confirmation not announced.** The "… u kopjua." message was inserted already filled; its status region now exists before it changes.
- **PDF link too small to tap.** It was 49×21 px at 375 px; it is now at least 40 px tall.
- **Search results skipped a heading level** (h1 → product h3s), found by the new E2E check. The results section now has a hidden h2 "Produktet e gjetura" that labels it.

**Checked, no change needed:**
- every field has its label, and the reason dropdown and details field are labelled;
- download links name the document ("Shkarko PDF e faturës SC-…");
- the invalid-link message is an alert, the closed deadline is plain text, and nothing scrolls horizontally at 375 px;
- every control in the order panel shows a visible focus indicator;
- all 21 text elements in the order panel meet contrast. The lowest is the muted 12.5 px text at 5.86:1, against 4.5:1 required.

**Left as is:** "Dërgo kërkesën" stays disabled until a reason is chosen, as on the account page. The reason dropdown is announced as required, so the button is reachable once a reason is picked.

**Regression checks:**
- The E2E's structural check now runs four more checks on every page: no live region holds controls (the toast library's own container excepted), every visible field has a label, every `aria-describedby` points at an existing element, and heading levels do not skip.
- The guest tracking step also checks the h2 order title, the announced status and the linked key hint.
- A new step checks that an invalid link is explained in an alert.
- 30 E2E steps pass, plus typecheck, lint and 25 web unit tests.

## Load harness: failures by reason (done)

`tests/load` used to report only an error count per endpoint, with the reasons scattered over stderr; that slowed bug 2's diagnosis. Its summary now ends with **failures by reason**, for each endpoint that had failures.
- **HTTP failures:** status plus the service's `error` message, e.g. `HTTP 503: upstream service unavailable`. The raw body is not used, so IDs in bodies don't split the groups.
- **Network errors:** grouped by kind: timeout, connection refused, connection reset, connection closed (EOF).
- **Saga failures:** by end state, e.g. `ended FAILED`, `ended PENDING_FRAUD_REVIEW`, `not final after 3m`.
- **Order polls:** failed polls of `GET /v1/orders` while waiting for sagas were not counted before; they now appear as `GET /v1/orders (poll)`.
- **Layout:** most frequent first, top 5 per endpoint, the rest as "other reasons". Nothing is printed when every request succeeded. The per-request stderr lines are unchanged.

**Tests:**
- `TestFailureReason`: status with and without an `error` message, a truncated long message, and each network error kind.
- `TestClientFailuresAreGrouped`: a real client against a test server, where a 409 keeps its message and a client timeout reads "timeout".
- `TestFailureSummaryKeepsTopReasons`: ordering, top 5 plus "other reasons", empty output.
- All pass, also with `-race`.
- **Live:**
  - a 20 s mixed run with no failures printed no failures section;
  - an 18 s browse run with the search container stopped for 5 s printed `GET /v1/search (119)` and `GET /v1/search/suggest (46)`, all `HTTP 503: upstream service unavailable`, with the other endpoints unaffected.
  - Search was started again and is healthy.

## Visual diff (stage 2 of removing Tailwind)

Stage 3 rewrites every class name, and a mistake there only shows up on screen. Before starting it, there is now a check that compares the storefront's look between two builds. It needs no new packages: headless Chrome takes the screenshots and also compares them, pixel by pixel on a canvas.

**How it works:**
- `tests/visual-diff.ps1 -SetBaseline` tags the current web image as `shopclass-web:baseline`.
- Each run, `docker-compose.visual.yml` recreates that image as `web-baseline` on port 3001, beside the live storefront on 3000. Both use the same gateway and data, and both page caches start fresh.
- `web/scripts/visual-diff.mjs` screenshots 11 pages on both builds at 1440 px (desktop) and 390 px (mobile, 2× pixels, touch): home, category, search, product, cart, checkout, order lookup, login, merchants, 404 and account. `-SignIn admin` adds the seller and admin panels, and `-TrackPath` adds a tracking-link page.
- **Before capturing:**
  - it signs in once and puts the same product in both carts;
  - it stops animations, transitions and the text caret, and swallows the browser's install prompt;
  - it scrolls through the page so lazy images load, then waits for fonts.
- A pixel counts as changed when a colour channel differs by more than 24. By default a page passes only with no changed pixels and the same size.
- Failing pages get both screenshots plus a diff image (changed pixels in red) in `tmp/visual-diff`, with `report.md`. The exit code is 1.
- A page that stalls fails after 90 s on its own instead of hanging the run.

**Tests:**
- **Same build on both sides:** all 22 screenshots match exactly, in about 5½ minutes.
- **One colour token planted** (`--color-cta-600` moved by 32 in the blue channel, barely visible):
  - 20 of 22 differ, from 0.06% (the logo's "Class" and the cart badge) to 4.4% (the category page on mobile, full of orange buttons);
  - the diff images mark exactly those elements.
  - Login and account at desktop, where the logo and badge are the only orange, changed 0.046% and slipped under the first allowance of 0.05%. The allowance is now 0, which identical builds still pass.
- Reverted and rebuilt: all 22 match again, with 0 changed pixels on every page under the zero allowance.

**Found and fixed while testing:**
- The browser's install prompt arrives at a random moment and showed the "Instalo aplikacionin" button on one build only. It is now swallowed before the page sees it.
- The first mobile page hung: it waited for lazy images in a carousel's off-screen slides, which never load. That wait now stops after 5 s.

## Storefront without Tailwind (stage 3)

The storefront's styling is now plain CSS. The only runtime dependencies are `next`, `react` and `react-dom`; `tailwindcss`, `@tailwindcss/postcss`, `tailwind-merge` and the PostCSS config are gone.

**How it is organised:**
- **CSS Modules:** each component has its stylesheet beside it (`product-card.tsx` → `product-card.module.css`): 50 modules with meaningful class names (`styles.priceLine`, `styles.sellerCard`).
- **Tokens:** design tokens are custom properties in `app/tokens.css`: colours, type scale, radii, shadows and animations.
- **Global CSS:** `app/globals.css` holds the reset, the page base and two global helpers, `sr-only` and `container-page`.
- **Semantic classes:** `app/components.css` keeps the semantic classes the account, order, seller and admin screens use, now written out as plain CSS.
- **Overrides:** cascade layers take over from `tailwind-merge`.
  - Shared components (everything in `components/ui`, plus any component that takes a `className` from its parent) sit in the `ui` layer.
  - Page modules are unlayered, so a class a page passes to a shared component wins.
  - Every layered module repeats the layer order, so it holds whichever stylesheet loads first.
- **`cn()`:** now a plain join; `variants()` is unchanged.

**How it was converted:** a one-off script asked Tailwind itself for the CSS of each class list, then rewrote it as readable CSS. It flattened nesting, resolved Tailwind's internal `--tw-*` variables and turned spacing arithmetic into plain values. The script was removed with Tailwind. I named every class by hand. The few cases it flagged, where one state only changed a variable another state uses, were written by hand: the red focus ring on invalid fields, and the coloured rings of status pills.

**Visual diff against the Tailwind build** (stage 2's check, all pages, signed in as admin so seller and admin are included):
- **Final result:** all 26 screenshots match the Tailwind build exactly, with 0 changed pixels.
  - 23 matched on the full run.
  - Home and merchants differed only in their merchants list. Admin sign-in creates a test merchant partway through, so the two builds' page caches held different lists. A recheck with fresh caches matched all 4.
- **First checkpoint:** every page differed. When a shared component's stylesheet loaded before `globals.css`, the `ui` layer ranked below the reset, which removed the header's borders and the navigation's padding. Fixed by repeating the layer order in each layered module.
- **Second checkpoint:** 18 of 22 matched. A class named `group` collided with the global `group` marker that `group-hover` styles use, and its border radius leaked onto every card. Renamed, and the name is now reserved.

**Found and fixed along the way:**
- "Lidhja u rikthye." (connection restored) flashed for 3 s after every page load, not only after a reconnect. It now shows only after the browser goes back online. The visual diff waits 3.5 s before capturing, so older builds compare cleanly.
- The E2E read brand names and the order reference through Tailwind class names. It now reads them from the markup structure and the "Referenca e porosisë" label.

**Found, not changed here:** selects never showed their dropdown arrow. The Tailwind class for the arrow image had spaces inside its URL, so it was never generated. The conversion keeps the arrow-less look, so the screenshots stay comparable.

**CSS size (gzip, per page):** 22.6 KB, up from 14.9 KB. Plain CSS repeats declarations that utility classes shared. Every page still loads its CSS in one go, from 2 to 4 files.

*Update, 4 December:* 16.3 KB on average (12.4 KB on sign-in, 20.2 KB on a product page). Turbopack's default chunking merged every route's CSS into what each page loaded; `experimental.cssChunking: "graph"` groups it per route instead (5 to 8 files per page). The account, seller, admin and sign-in classes moved out of the global `components.css` into stylesheets their routes import, and 20 rules no markup used were deleted. The graph build matched the previous build pixel for pixel on all 26 pages.

**Tests:** typecheck, lint, 27 web unit tests, the production build and all 30 E2E steps pass.

## How to rerun

```powershell
go test ./...
cd web; npm test; npm run lint; npm run build; npm run test:e2e
powershell -File tests\compose-smoke.ps1
powershell -File tests\visual-diff.ps1            # after -SetBaseline on the build to compare against
cd web; node scripts/perf.mjs                      # page speed on a throttled phone (slow 4G, CPU x4)
go run ./tests/load -scenario all -duration 60s -concurrency 32 -customers 120
python tests/load/stages.py 3
go run ./tests/load -scenario checkout -duration 60s -customers 400
go run ./tests/load -scenario checkout -rate 20 -duration 30s -customers 200   # steady arrival
```

Race and integration tests, as CI runs them, in a throwaway container:

```powershell
docker network create sc-itest
docker run -d --name sc-itest-pg --network sc-itest -e POSTGRES_USER=shopclass -e POSTGRES_PASSWORD=integration postgres:17-alpine
docker run --rm --network sc-itest -v ${PWD}:/src -v $(go env GOMODCACHE):/go/pkg/mod -w /src -e GOPROXY=off -e CGO_ENABLED=1 `
  -e TEST_DATABASE_URL="postgres://shopclass:integration@sc-itest-pg:5432/postgres?sslmode=disable" `
  golang:1.27.4 sh -c 'go test -race -tags integration -count=1 $(go list ./... | grep -v /web/)'
```
