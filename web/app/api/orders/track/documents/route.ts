import { applyCorrelationHeaders } from "../../../correlation";
import { linkToken } from "../token";

const documentsRequestTimeoutMs = 5_000;

/** The issued invoices and credit notes of the order a documents link names. */
export async function GET(request: Request) {
  const token = linkToken(request);
  if (!token) {
    return Response.json({ error: "document link is invalid or has expired" }, { status: 404 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers();
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/invoice-documents?t=${encodeURIComponent(token)}`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(documentsRequestTimeoutMs)]),
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: {
        "content-type": response.headers.get("content-type") ?? "application/json",
        "cache-control": "no-store",
      },
    });
  } catch {
    return Response.json({ error: "Invoice service is temporarily unavailable." }, { status: 503 });
  }
}
