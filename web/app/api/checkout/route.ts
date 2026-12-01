import { readLimitedRequestText } from "../request-limits";
import { applyCorrelationHeaders } from "../correlation";

type CheckoutLine = { productId: string; quantity: number };
type Contact = { name: string; email: string; phone: string };
type Delivery = { address: string; city: string; postalCode: string; note: string };

// Quote + checkout through the gateway, which allows checkout 25s upstream.
// Stays below the browser's 20s abort so the storefront can still answer.
const checkoutRequestTimeoutMs = 18_000;

function jsonError(error: string, status: number) {
  return Response.json({ error }, { status });
}

function proxyError(response: Response) {
  return new Response(response.body, {
    status: response.status,
    headers: {
      "content-type": response.headers.get("content-type") ?? "application/json",
    },
  });
}

export async function POST(request: Request) {
  const idempotencyKey = request.headers.get("idempotency-key") ?? "";
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(idempotencyKey)) {
    return jsonError("A valid idempotency key is required.", 400);
  }

  let body: unknown;
  try {
    const limited = await readLimitedRequestText(request);
    if (!limited.ok) return jsonError(limited.error, limited.status);
    body = JSON.parse(limited.text);
  } catch {
    return jsonError("A valid checkout request is required.", 400);
  }

  if (!body || typeof body !== "object") {
    return jsonError("A valid checkout request is required.", 400);
  }
  const payload = body as { currency?: unknown; lines?: unknown; contact?: unknown; delivery?: unknown; paymentMethod?: unknown; couponCode?: unknown };
  const couponCode = typeof payload.couponCode === "string" ? payload.couponCode.trim() : "";
  if ((payload.couponCode !== undefined && typeof payload.couponCode !== "string") || couponCode.length > 40) {
    return jsonError("The coupon code is invalid.", 400);
  }
  const paymentMethod = payload.paymentMethod === undefined ? "COD" : payload.paymentMethod;
  if (
    typeof payload.currency !== "string" ||
    !/^[a-z]{3}$/i.test(payload.currency) ||
    !allowedPaymentMethod(paymentMethod) ||
    !Array.isArray(payload.lines) ||
    payload.lines.length === 0 ||
    payload.lines.length > 50
  ) {
    return jsonError("A valid currency and at least one cart line are required.", 400);
  }

  const lines: CheckoutLine[] = [];
  for (const line of payload.lines) {
    if (
      !line ||
      typeof line !== "object" ||
      typeof line.productId !== "string" ||
      line.productId.trim() === "" ||
      !Number.isInteger(line.quantity) ||
      line.quantity < 1 ||
      line.quantity > 99
    ) {
      return jsonError("Every cart line must have a product and a quantity from 1 to 99.", 400);
    }
    lines.push({ productId: line.productId, quantity: line.quantity });
  }
  if (!payload.contact || typeof payload.contact !== "object" || !payload.delivery || typeof payload.delivery !== "object") {
    return jsonError("Contact and delivery details are required.", 400);
  }
  const contactInput = payload.contact as Record<string, unknown>;
  const deliveryInput = payload.delivery as Record<string, unknown>;
  if (!isText(contactInput.name, 160) || !isEmail(contactInput.email) || !isText(contactInput.phone, 50) ||
      !isText(deliveryInput.address, 300) || !isText(deliveryInput.city, 120) ||
      !isOptionalText(deliveryInput.postalCode, 32) || !isOptionalText(deliveryInput.note, 1000)) {
    return jsonError("Valid contact and delivery details are required.", 400);
  }
  const contact: Contact = { name: contactInput.name.trim(), email: contactInput.email.trim(), phone: contactInput.phone.trim() };
  const delivery: Delivery = { address: deliveryInput.address.trim(), city: deliveryInput.city.trim(), postalCode: (deliveryInput.postalCode as string).trim(), note: (deliveryInput.note as string).trim() };

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const cookie = request.headers.get("cookie") ?? "";
  const correlationHeaders = new Headers({ cookie });
  applyCorrelationHeaders(request, correlationHeaders);
  const signal = AbortSignal.any([request.signal, AbortSignal.timeout(checkoutRequestTimeoutMs)]);

  try {
    const quoteHeaders = new Headers(correlationHeaders);
    quoteHeaders.set("idempotency-key", idempotencyKey);
    quoteHeaders.set("content-type", "application/json");
    const quoteResponse = await fetch(`${gateway}/v1/quotes`, {
      method: "POST",
      headers: quoteHeaders,
      body: JSON.stringify({
        idempotencyKey,
        currency: payload.currency.toUpperCase(),
        couponCode,
        lines,
      }),
      cache: "no-store",
      signal,
    });
    if (!quoteResponse.ok) return proxyError(quoteResponse);

    const quote: unknown = await quoteResponse.json();
    if (!quote || typeof quote !== "object" || !("id" in quote) || typeof quote.id !== "string" || !quote.id) {
      return jsonError("The pricing service returned an invalid quote.", 502);
    }

    const checkoutHeaders = new Headers(correlationHeaders);
    checkoutHeaders.set("idempotency-key", idempotencyKey);
    checkoutHeaders.set("content-type", "application/json");
    const checkoutResponse = await fetch(`${gateway}/v1/checkouts`, {
      method: "POST",
      headers: checkoutHeaders,
      body: JSON.stringify({ quoteId: quote.id, contact, delivery, paymentMethod }),
      cache: "no-store",
      signal,
    });
    return proxyError(checkoutResponse);
  } catch {
    return jsonError("Checkout services are temporarily unavailable. Please try again.", 503);
  }
}

const installmentMethods = new Set(["INSTALLMENT_NLB", "INSTALLMENT_RAIFFEISEN", "INSTALLMENT_TEB", "INSTALLMENT_PROCREDIT"]);

function allowedPaymentMethod(method: unknown) {
  if (method === "COD" || method === "RAIFFEISEN") return true;
  return typeof method === "string" && installmentMethods.has(method) &&
    process.env.CHECKOUT_INSTALLMENTS_ENABLED === "true";
}

function isText(value: unknown, max: number): value is string {
  return typeof value === "string" && value.trim().length > 0 && value.length <= max;
}

function isOptionalText(value: unknown, max: number): value is string {
  return typeof value === "string" && value.length <= max;
}

function isEmail(value: unknown): value is string {
  return isText(value, 254) && value.includes("@");
}
