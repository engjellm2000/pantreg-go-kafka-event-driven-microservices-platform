import { readLimitedRequestText } from "../request-limits";
import { applyCorrelationHeaders } from "../correlation";

const returnReadTimeoutMs = 5_000;
const returnSubmitTimeoutMs = 10_000;

export async function GET(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const cursor = new URL(request.url).searchParams.get("cursor");
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  if (cursor) headers.set("cursor", cursor);
  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(returnReadTimeoutMs)]);
    const response = await fetch(`${gateway}/v1/returns`, {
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
    return Response.json({ error: "Return service is temporarily unavailable." }, { status: 503 });
  }
}

export async function POST(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const limited = await readLimitedRequestText(request);
    if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
    const headers = new Headers({
      cookie: request.headers.get("cookie") ?? "",
      "content-type": "application/json",
    });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/returns`, {
      method: "POST",
      headers,
      body: limited.text,
      cache: "no-store",
      signal: AbortSignal.timeout(returnSubmitTimeoutMs),
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Return service is temporarily unavailable." }, { status: 503 });
  }
}

