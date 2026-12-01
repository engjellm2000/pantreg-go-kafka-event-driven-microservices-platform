import { readLimitedRequestText } from "../request-limits";
import { applyCorrelationHeaders } from "../correlation";

/** Forwards an allow-listed admin request to the gateway with the session cookie. */
export async function forwardAdmin(request: Request, upstreamPath: string) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  let body: string | undefined;
  if (request.method === "POST" || request.method === "PUT") {
    const limited = await readLimitedRequestText(request);
    if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
    body = limited.text;
    headers.set("content-type", "application/json");
  }
  try {
    const response = await fetch(`${gateway}${upstreamPath}`, {
      method: request.method, headers, body, cache: "no-store", signal: AbortSignal.timeout(10_000),
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Administration service is temporarily unavailable." }, { status: 503 });
  }
}
