# Analytics API

`GET /v1/analytics/popular-products?merchantId=<id>&limit=4` returns
product IDs ranked by paid orders from the last 30 days for that merchant.
For a marketplace-wide ranking, `merchantId` may be replaced by a
comma-separated `merchantIds` list containing up to 100 IDs; products are
ranked across those sellers, with at most one top listing per merchant, and
the response remains aggregated.
Products are included only after at least five distinct orders have been paid.
Exactly one merchant selector is required; `limit` defaults to 4 and must be
between 1 and 20.
The response contains aggregate `paidOrders` and `units` counts; it does not
include customer identifiers or browsing events.

The analytics consumer stages order-line product and merchant IDs only until
the order is paid, cancelled, failed, or compensated. Unresolved order-line
snapshots are removed after 14 days. Daily popularity aggregates and
paid-order deduplication records are retained for 30 days.
