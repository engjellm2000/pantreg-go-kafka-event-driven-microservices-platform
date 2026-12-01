import { applyCorrelationHeaders } from "../correlation";

export async function GET(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const headers = new Headers();
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/homepage`, {
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(3_000),
    });
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Homepage content is temporarily unavailable." }, { status: 503 });
  }
}
