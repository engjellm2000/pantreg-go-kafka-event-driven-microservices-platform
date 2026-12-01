import { readLimitedRequestText } from "../../../../request-limits";
import { applyCorrelationHeaders } from "../../../../correlation";

/** Records that approved returned goods arrived back (optionally restocked). */
export async function POST(request: Request, context: { params: Promise<{ id: string }> }) {
  const { id } = await context.params;
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const limited = await readLimitedRequestText(request);
    if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
    const headers = new Headers({ cookie: request.headers.get("cookie") ?? "", "content-type": "application/json" });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/admin/returns/${encodeURIComponent(id)}/receive`, {
      method: "POST", headers, body: limited.text, cache: "no-store",
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Administration service is temporarily unavailable." }, { status: 503 });
  }
}
