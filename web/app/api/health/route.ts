export async function GET() {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const response = await fetch(`${gateway}/readyz`, {
      cache: "no-store",
      signal: AbortSignal.timeout(2_000),
    });
    if (!response.ok) {
      return Response.json({ status: "degraded", gateway: "unavailable" }, {
        status: 503,
        headers: { "Cache-Control": "no-store" },
      });
    }
    return Response.json({ status: "ok", gateway: "ok" }, {
      status: 200,
      headers: { "Cache-Control": "no-store" },
    });
  } catch {
    return Response.json({ status: "degraded", gateway: "unavailable" }, {
      status: 503,
      headers: { "Cache-Control": "no-store" },
    });
  }
}
