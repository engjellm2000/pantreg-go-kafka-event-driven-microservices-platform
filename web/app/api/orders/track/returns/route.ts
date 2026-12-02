import { applyCorrelationHeaders } from "../../../correlation";
import { readLimitedRequestText } from "../../../request-limits";
import { linkToken } from "../token";

const returnReadTimeoutMs = 5_000;
const returnSubmitTimeoutMs = 10_000;

async function forward(request: Request, init: { method: string; body?: string; timeoutMs: number }) {
  const token = linkToken(request);
  if (!token) {
    return Response.json({ error: "return link is invalid or has expired" }, { status: 404 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers(init.body === undefined ? {} : { "content-type": "application/json" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/return-links?t=${encodeURIComponent(token)}`, {
      method: init.method,
      headers,
      body: init.body,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(init.timeoutMs)]),
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: {
        "content-type": response.headers.get("content-type") ?? "application/json",
        "cache-control": "no-store",
      },
    });
  } catch {
    return Response.json({ error: "Return service is temporarily unavailable." }, { status: 503 });
  }
}

/** The return status of the order a documents link names (no sign-in). */
export async function GET(request: Request) {
  return forward(request, { method: "GET", timeoutMs: returnReadTimeoutMs });
}

/** Requests a return for the order a documents link names (no sign-in). */
export async function POST(request: Request) {
  const limited = await readLimitedRequestText(request);
  if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
  return forward(request, { method: "POST", body: limited.text, timeoutMs: returnSubmitTimeoutMs });
}
