import { applyCorrelationHeaders } from "../../correlation";

const suggestionRequestTimeoutMs = 3_000;

function jsonError(message: string, status: number) {
  return Response.json({ error: message }, { status });
}

export async function GET(request: Request) {
  const query = new URL(request.url).searchParams.get("q")?.trim() ?? "";
  const length = Array.from(query).length;
  if (length < 2) return Response.json({ query, items: [] });
  if (length > 120) return jsonError("Kërkimi nuk mund të kalojë 120 shkronja.", 400);

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const target = new URL("/v1/search/suggestions", gateway);
  target.searchParams.set("q", query);
  try {
    const signal = AbortSignal.any([request.signal, AbortSignal.timeout(suggestionRequestTimeoutMs)]);
    const headers = new Headers();
    applyCorrelationHeaders(request, headers);
    const response = await fetch(target, { headers, cache: "no-store", signal });
    return new Response(response.body, {
      status: response.status,
      headers: {
        "content-type": response.headers.get("content-type") ?? "application/json",
        "cache-control": "no-store",
      },
    });
  } catch {
    return jsonError("Sugjerimet nuk mund të ngarkoheshin.", 503);
  }
}
