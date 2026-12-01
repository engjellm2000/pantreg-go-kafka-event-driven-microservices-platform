import { readLimitedRequestText } from "../request-limits";
import { applyCorrelationHeaders } from "../correlation";

const stockAlertRequestTimeoutMs = 5_000;

function jsonError(error: string, status: number) {
  return Response.json({ error }, { status });
}

export async function GET(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/stock-alerts`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(stockAlertRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return jsonError("Stock alerts are temporarily unavailable.", 503);
  }
}

export async function POST(request: Request) {
  const limited = await readLimitedRequestText(request);
  if (!limited.ok) return jsonError(limited.error, limited.status);
  try {
    const payload: unknown = JSON.parse(limited.text);
    if (!payload || typeof payload !== "object" || Array.isArray(payload)) {
      return jsonError("A valid product is required.", 400);
    }
  } catch {
    return jsonError("A valid product is required.", 400);
  }

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({
    cookie: request.headers.get("cookie") ?? "",
    "content-type": "application/json",
  });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/stock-alerts`, {
      method: "POST",
      headers,
      body: limited.text,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(stockAlertRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return jsonError("Stock alerts are temporarily unavailable.", 503);
  }
}
