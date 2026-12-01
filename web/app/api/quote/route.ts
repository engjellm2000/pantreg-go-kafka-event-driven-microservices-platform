import { readLimitedRequestText } from "../request-limits";
import { applyCorrelationHeaders } from "../correlation";

/**
 * Authoritative price preview for checkout: subtotal, per-seller shipping,
 * coupon discount, VAT included and total, computed by the pricing service.
 * The preview quote is never consumed; checkout requests its own.
 */
export async function POST(request: Request) {
  let body: unknown;
  try {
    const limited = await readLimitedRequestText(request);
    if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
    body = JSON.parse(limited.text);
  } catch {
    return Response.json({ error: "A valid quote request is required." }, { status: 400 });
  }
  const payload = body as { currency?: unknown; lines?: unknown; couponCode?: unknown };
  if (typeof payload.currency !== "string" || !/^[a-z]{3}$/i.test(payload.currency) ||
      !Array.isArray(payload.lines) || payload.lines.length === 0 || payload.lines.length > 50 ||
      (payload.couponCode !== undefined && (typeof payload.couponCode !== "string" || payload.couponCode.length > 40))) {
    return Response.json({ error: "A valid currency, cart lines and optional coupon are required." }, { status: 400 });
  }
  const lines = [];
  for (const line of payload.lines as Array<Record<string, unknown>>) {
    if (!line || typeof line.productId !== "string" || !line.productId.trim() ||
        !Number.isInteger(line.quantity) || (line.quantity as number) < 1 || (line.quantity as number) > 99) {
      return Response.json({ error: "Every cart line must have a product and a quantity from 1 to 99." }, { status: 400 });
    }
    lines.push({ productId: line.productId, quantity: line.quantity });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const key = crypto.randomUUID();
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "", "content-type": "application/json", "idempotency-key": key });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/quotes`, {
      method: "POST",
      headers,
      body: JSON.stringify({ idempotencyKey: key, currency: payload.currency.toUpperCase(), lines,
        couponCode: typeof payload.couponCode === "string" ? payload.couponCode.trim() : "" }),
      cache: "no-store",
      signal: AbortSignal.timeout(8_000),
    });
    const text = await response.text();
    if (!response.ok) return new Response(text, { status: response.status, headers: { "content-type": "application/json" } });
    const quote = JSON.parse(text) as Record<string, unknown>;
    return Response.json({
      subtotalMinor: quote.subtotalMinor, shippingMinor: quote.shippingMinor, discountMinor: quote.discountMinor,
      vatMinor: quote.vatMinor, totalMinor: quote.totalMinor, currency: quote.currency, couponCode: quote.couponCode ?? "",
    }, { headers: { "cache-control": "no-store" } });
  } catch {
    return Response.json({ error: "Pricing is temporarily unavailable." }, { status: 503 });
  }
}
