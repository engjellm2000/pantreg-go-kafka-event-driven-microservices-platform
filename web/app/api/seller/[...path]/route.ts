import { isListingId } from "../listing-id";
import { readLimitedRequestText } from "../../request-limits";
import { applyCorrelationHeaders } from "../../correlation";

const sellerRequestTimeoutMs = 5_000;

async function forward(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  const action = path.join("/");
  let upstreamPath: string | null = null;
  if (action === "directory" && request.method === "GET") {
    upstreamPath = "/v1/seller/directory";
  } else if (action === "profile" && request.method === "PUT") {
    upstreamPath = "/v1/seller/profile";
  } else if (action === "terms" && request.method === "POST") {
    upstreamPath = "/v1/seller/terms";
  } else if (action === "payout-account" && (request.method === "GET" || request.method === "PUT")) {
    upstreamPath = "/v1/seller/payout-account";
  } else if ((action === "applications" || action === "dashboard") &&
      (request.method === "GET" || request.method === "POST")) {
    upstreamPath = `/v1/seller/${action}`;
  } else if (action === "products" && request.method === "GET") {
    upstreamPath = "/v1/seller/products";
  } else if (action === "products" && request.method === "POST") {
    upstreamPath = "/v1/products";
  } else if (path[0] === "products" && isListingId(path[1] ?? "")) {
    const id = encodeURIComponent(path[1]);
    if (path.length === 2 && request.method === "PUT") {
      upstreamPath = `/v1/products/${id}`;
    } else if (path.length === 3 && path[2] === "submit" && request.method === "POST") {
      upstreamPath = `/v1/seller/products/${id}/submit`;
    } else if (path.length === 3 && path[2] === "stock" && (request.method === "GET" || request.method === "PUT")) {
      upstreamPath = `/v1/seller/products/${id}/stock`;
    }
  }
  if (action === "shipments" && request.method === "GET") {
    upstreamPath = "/v1/seller/shipments";
  } else if (action === "earnings" && request.method === "GET") {
    upstreamPath = "/v1/seller/earnings";
  } else if (action === "analytics" && request.method === "GET") {
    upstreamPath = "/v1/seller/analytics";
  } else if (path[0] === "shipments" && path.length === 3 && path[2] === "status" && request.method === "PATCH" &&
      isListingId(path[1] ?? "")) {
    upstreamPath = `/v1/seller/shipments/${encodeURIComponent(path[1])}/status`;
  }
  if (!upstreamPath) return Response.json({ error: "not found" }, { status: 404 });

  const headers = new Headers();
  const contentType = request.headers.get("content-type");
  const cookie = request.headers.get("cookie");
  if (contentType) headers.set("content-type", contentType);
  if (cookie) headers.set("cookie", cookie);
  applyCorrelationHeaders(request, headers);

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    let requestText: string | undefined;
    if (request.method !== "GET") {
      const limited = await readLimitedRequestText(request);
      if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
      requestText = limited.text;
    }
    const target = new URL(upstreamPath, gateway);
    if (action === "analytics") {
      const days = new URL(request.url).searchParams.get("days");
      if (days === "7" || days === "30") target.searchParams.set("days", days);
    }
    if (path.length === 1 && path[0] === "products" && request.method === "GET") {
      const incoming = new URL(request.url).searchParams;
      for (const key of ["limit", "cursor"]) {
        const value = incoming.get(key);
        if (value !== null) target.searchParams.set(key, value);
      }
    }
    const response = await fetch(target, {
      method: request.method,
      headers,
      body: request.method === "GET" ? undefined : requestText,
      cache: "no-store",
      signal: AbortSignal.timeout(sellerRequestTimeoutMs),
    });
    const responseHeaders = new Headers({
      "content-type": response.headers.get("content-type") ?? "application/json",
      "cache-control": "no-store",
    });
    for (const name of ["x-next-cursor", "x-has-more"]) {
      const value = response.headers.get(name);
      if (value !== null) responseHeaders.set(name, value);
    }
    return new Response(await response.text(), {
      status: response.status,
      headers: responseHeaders,
    });
  } catch {
    return Response.json({ error: "Seller service is temporarily unavailable." }, { status: 503 });
  }
}

export async function GET(request: Request, context: { params: Promise<{ path: string[] }> }) { return forward(request, context); }
export async function POST(request: Request, context: { params: Promise<{ path: string[] }> }) { return forward(request, context); }
export async function PUT(request: Request, context: { params: Promise<{ path: string[] }> }) { return forward(request, context); }
export async function PATCH(request: Request, context: { params: Promise<{ path: string[] }> }) { return forward(request, context); }
