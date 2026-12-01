import { applyCorrelationHeaders } from "../../correlation";

export async function GET(request: Request) {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/admin/returns`, {
      headers,
      cache: "no-store",
    });
    return new Response(await response.text(), {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
    });
  } catch {
    return Response.json({ error: "Administration service is temporarily unavailable." }, { status: 503 });
  }
}
