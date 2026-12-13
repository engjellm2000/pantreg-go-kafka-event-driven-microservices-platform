import { applyCorrelationHeaders } from "../../correlation";

const statuses = new Set(["REQUESTED", "APPROVED", "REJECTED", "RECEIVED"]);
const idPattern = /^[A-Za-z0-9_-]{1,128}$/;

/** Return requests for the console, optionally one status or one order. */
export async function GET(request: Request) {
  const url = new URL(request.url);
  const query = new URLSearchParams();
  const status = url.searchParams.get("status") ?? "";
  const orderId = url.searchParams.get("orderId") ?? "";
  if (status && statuses.has(status)) query.set("status", status);
  if (orderId && idPattern.test(orderId)) query.set("orderId", orderId);
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/admin/returns${query.size ? `?${query}` : ""}`, {
      headers,
      cache: "no-store",
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json", "cache-control": "no-store" },
    });
  } catch {
    return Response.json({ error: "Administration service is temporarily unavailable." }, { status: 503 });
  }
}
