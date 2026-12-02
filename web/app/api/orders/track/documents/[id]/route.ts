import { applyCorrelationHeaders } from "../../../../correlation";
import { linkToken } from "../../token";

const documentPdfTimeoutMs = 15_000;

/** One issued document's PDF, through a documents link (no sign-in). */
export async function GET(request: Request, context: { params: Promise<{ id: string }> }) {
  const { id } = await context.params;
  const token = linkToken(request);
  if (!token) {
    return Response.json({ error: "document link is invalid or has expired" }, { status: 404 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const upstreamHeaders = new Headers();
  applyCorrelationHeaders(request, upstreamHeaders);
  try {
    const response = await fetch(
      `${gateway}/v1/invoice-documents/${encodeURIComponent(id)}/pdf?t=${encodeURIComponent(token)}`,
      {
        headers: upstreamHeaders,
        cache: "no-store",
        signal: AbortSignal.any([request.signal, AbortSignal.timeout(documentPdfTimeoutMs)]),
      },
    );
    const headers = new Headers({ "cache-control": "no-store" });
    for (const name of ["content-type", "content-disposition", "content-length"]) {
      const value = response.headers.get(name);
      if (value) headers.set(name, value);
    }
    return new Response(response.body, { status: response.status, headers });
  } catch {
    return Response.json({ error: "Invoice service is temporarily unavailable." }, { status: 503 });
  }
}
