import { revalidatePath, revalidateTag } from "next/cache";
import { applyCorrelationHeaders } from "../../correlation";
import { readLimitedRequestText } from "../../request-limits";
import { resolveAdminRoute } from "../admin-routes";

type Context = { params: Promise<{ path: string[] }> };

/** Forwards an allow-listed console request to the gateway with the session cookie. */
async function forward(request: Request, context: Context) {
  const { path } = await context.params;
  const route = resolveAdminRoute(request.method, path, new URL(request.url).searchParams);
  if (!route) return Response.json({ error: "not found" }, { status: 404 });
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  const idempotencyKey = request.headers.get("idempotency-key");
  if (idempotencyKey) headers.set("idempotency-key", idempotencyKey);
  let body = route.body;
  if (body === undefined && route.bodyLimit > 0) {
    const limited = await readLimitedRequestText(request, route.bodyLimit);
    if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
    body = limited.text || undefined;
  }
  if (body !== undefined) headers.set("content-type", "application/json");
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const response = await fetch(`${gateway}${route.upstream}`, {
      method: route.method ?? request.method,
      headers,
      body,
      cache: "no-store",
      signal: AbortSignal.timeout(15_000),
    });
    if (response.ok && route.upstream === "/v1/admin/homepage/publish") {
      // Show the new homepage now rather than after the cache window.
      revalidateTag("homepage", { expire: 0 });
      revalidatePath("/storefront-home/current");
    }
    const text = await response.text();
    return new Response(response.status === 204 ? null : text, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json", "cache-control": "no-store" },
    });
  } catch {
    return Response.json({ error: "Administration service is temporarily unavailable." }, { status: 503 });
  }
}

export const GET = forward;
export const POST = forward;
export const PUT = forward;
export const PATCH = forward;
