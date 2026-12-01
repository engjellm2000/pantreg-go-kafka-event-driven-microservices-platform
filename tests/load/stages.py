"""Per-stage saga latency from database timestamps (local compose stack).

Usage: python tests/load/stages.py [minutes]

Joins, per order placed in the last N minutes (default 5):
  checkout row created -> CheckoutStarted published -> order row created
  -> OrderPlaced published -> reservation made -> fraud assessed
  -> PaymentRequested -> order CONFIRMED (orders.updated_at)
and prints p50/p95 of each hop. Reads only; never writes.
"""
import subprocess
import sys
from datetime import datetime

MINUTES = int(sys.argv[1]) if len(sys.argv) > 1 else 5


def rows(service, sql):
    db = service.replace("-", "_")
    out = subprocess.run(
        ["docker", "compose", "exec", "-T", f"{service}-db", "psql", "-U", db, "-d", db, "-tA", "-F", "|", "-c", sql],
        capture_output=True, text=True, check=True, encoding="utf-8").stdout
    return [line.split("|") for line in out.splitlines() if line.strip()]


def ts(value):
    return datetime.fromisoformat(value.replace(" ", "T")) if value else None


window = f"now() - interval '{MINUTES} minutes'"
epoch = "to_char({0} at time zone 'UTC','YYYY-MM-DD HH24:MI:SS.US')"
checkouts = {r[0]: ts(r[1]) for r in rows("checkout", f"select id,{epoch.format('created_at')} from checkouts where created_at > {window}")}
started = {r[0]: ts(r[1]) for r in rows("checkout", f"select event_key,{epoch.format('published_at')} from outbox where payload->>'type' like '%CheckoutStarted' and occurred_at > {window}")}
orders = {r[0]: (r[1], ts(r[2]), r[3], ts(r[4])) for r in rows("orders", f"select id,checkout_id,{epoch.format('created_at')},status,{epoch.format('updated_at')} from orders where created_at > {window}")}
placed = {r[0]: ts(r[1]) for r in rows("orders", f"select event_key,{epoch.format('published_at')} from outbox where payload->>'type' like '%OrderPlaced' and occurred_at > {window}")}
payreq = {r[0]: ts(r[1]) for r in rows("orders", f"select event_key,{epoch.format('occurred_at')} from outbox where payload->>'type' like '%PaymentRequested' and occurred_at > {window}")}
reserved = {r[0]: ts(r[1]) for r in rows("inventory", f"select payload->'data'->>'orderId',{epoch.format('occurred_at')} from outbox where payload->>'type' like '%ReservationMade' and occurred_at > {window}")}
assessed = {r[0]: ts(r[1]) for r in rows("fraud", f"select payload->'data'->>'orderId',{epoch.format('occurred_at')} from outbox where payload->>'type' like '%AssessmentCompleted' and occurred_at > {window}")}

hops = {name: [] for name in [
    "checkout committed -> CheckoutStarted published",
    "CheckoutStarted published -> order created",
    "order created -> OrderPlaced published",
    "OrderPlaced published -> reservation made",
    "OrderPlaced published -> fraud assessed",
    "max(reserved,assessed) -> PaymentRequested",
    "PaymentRequested -> CONFIRMED",
    "TOTAL checkout -> CONFIRMED",
]}
statuses = {}
for order_id, (checkout_id, created, status, updated) in orders.items():
    statuses[status] = statuses.get(status, 0) + 1
    c, s, p, r, a, q = checkouts.get(checkout_id), started.get(checkout_id), placed.get(order_id), reserved.get(order_id), assessed.get(order_id), payreq.get(order_id)
    pairs = [(c, s, 0), (s, created, 1), (created, p, 2), (p, r, 3), (p, a, 4)]
    if r and a and q:
        pairs.append((max(r, a), q, 5))
    if q and status in ("CONFIRMED", "PAID"):
        pairs.append((q, updated, 6))
    if c and status in ("CONFIRMED", "PAID"):
        pairs.append((c, updated, 7))
    names = list(hops)
    for start, end, index in pairs:
        if start and end:
            hops[names[index]].append((end - start).total_seconds())


def pct(values, p):
    values = sorted(values)
    return values[min(len(values) - 1, int(len(values) * p))] if values else float("nan")


print(f"orders in window: {len(orders)}  statuses: {statuses}")
print(f"{'hop':48} {'n':>5} {'p50':>8} {'p95':>8} {'max':>8}")
for name, values in hops.items():
    print(f"{name:48} {len(values):5} {pct(values, .5):8.3f} {pct(values, .95):8.3f} {max(values) if values else float('nan'):8.3f}")
