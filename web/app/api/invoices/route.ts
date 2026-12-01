import { applyCorrelationHeaders } from "../correlation";

const invoiceListTimeoutMs = 5_000;

export async function GET(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const cursor = new URL(request.url).searchParams.get("cursor");
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  if (cursor) headers.set("cursor", cursor);
  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(invoiceListTimeoutMs)]);
    const response = await fetch(`${gateway}/v1/invoices`, {
      headers,
      cache: "no-store",
      signal,
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: {
        "content-type": response.headers.get("content-type") ?? "application/json",
        ...(response.headers.get("x-next-cursor")
          ? { "x-next-cursor": response.headers.get("x-next-cursor") ?? "" }
          : {}),
      },
    });
  } catch {
    return Response.json({ error: "Invoice service is temporarily unavailable." }, { status: 503 });
  }
}
