import { applyCorrelationHeaders } from "../../../correlation";

const invoicePdfTimeoutMs = 15_000;

export async function GET(request: Request, context: { params: Promise<{ id: string }> }) {
  const { id } = await context.params;
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(invoicePdfTimeoutMs)]);
    const upstreamHeaders = new Headers({ cookie: request.headers.get("cookie") ?? "" });
    applyCorrelationHeaders(request, upstreamHeaders);
    const response = await fetch(`${gateway}/v1/invoices/${encodeURIComponent(id)}/pdf`, {
      headers: upstreamHeaders,
      cache: "no-store",
      signal,
    });
    const headers = new Headers();
    for (const name of ["content-type", "content-disposition", "content-length"]) {
      const value = response.headers.get(name);
      if (value) headers.set(name, value);
    }
    return new Response(response.body, { status: response.status, headers });
  } catch {
    return Response.json({ error: "Invoice service is temporarily unavailable." }, { status: 503 });
  }
}
