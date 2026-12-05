import { revalidatePath, revalidateTag } from "next/cache";
import { applyCorrelationHeaders } from "../../correlation";

export async function GET(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  const action = path.join("/");
  const allowed = new Set(["sellers", "commissions", "settlements/balances", "homepage", "products", "reviews"]);
  if (!allowed.has(action)) return Response.json({ error: "not found" }, { status: 404 });
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const target = action === "sellers"
    ? "/v1/admin/sellers"
    : action === "commissions"
      ? "/v1/commissions"
      : action === "homepage"
        ? "/v1/admin/homepage"
        : action === "products"
          ? "/v1/admin/products"
          : action === "reviews"
            ? "/v1/admin/reviews"
            : "/v1/settlements/balances";
  try {
    const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}${target}`, {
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

export async function PUT(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.length !== 2 || path[0] !== "homepage" || path[1] !== "draft") {
    return Response.json({ error: "not found" }, { status: 404 });
  }
  const body = await request.text();
  if (new TextEncoder().encode(body).byteLength > 128 * 1024) {
    return Response.json({ error: "Homepage request is too large." }, { status: 413 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const headers = new Headers({
      cookie: request.headers.get("cookie") ?? "",
      "content-type": "application/json",
    });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/admin/homepage/draft`, {
      method: "PUT",
      headers,
      body,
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

export async function POST(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.length === 2 && path[0] === "homepage" && path[1] === "publish") {
    const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
    try {
      const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
      applyCorrelationHeaders(request, headers);
      const response = await fetch(`${gateway}/v1/admin/homepage/publish`, {
        method: "POST",
        headers,
        cache: "no-store",
      });
      if (response.ok) {
        // Show the new homepage now rather than after the cache window.
        revalidateTag("homepage", { expire: 0 });
        revalidatePath("/storefront-home/current");
      }
      return new Response(await response.text(), {
        status: response.status,
        headers: { "content-type": response.headers.get("content-type") ?? "application/json" },
      });
    } catch {
      return Response.json({ error: "Administration service is temporarily unavailable." }, { status: 503 });
    }
  }
  // Review moderation: reviews/{id}/approve or /reject (PATCH to the reviews service).
  if (path.length === 3 && path[0] === "reviews" && ["approve", "reject"].includes(path[2])) {
    const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
    try {
      const headers = new Headers({ cookie: request.headers.get("cookie") ?? "", "content-type": "application/json" });
      applyCorrelationHeaders(request, headers);
      const response = await fetch(`${gateway}/v1/admin/reviews/${encodeURIComponent(path[1])}`, {
        method: "PATCH",
        headers,
        body: JSON.stringify({ status: path[2] === "approve" ? "APPROVED" : "REJECTED" }),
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
  // Seller moderation, and listing review: products/{id}/approve or /reject.
  const sellerAction = path.length === 3 && path[0] === "sellers" && ["approve", "suspend"].includes(path[2]);
  const listingAction = path.length === 3 && path[0] === "products" && ["approve", "reject"].includes(path[2]);
  if (!sellerAction && !listingAction) {
    return Response.json({ error: "not found" }, { status: 404 });
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
    applyCorrelationHeaders(request, headers);
    const response = await fetch(`${gateway}/v1/admin/${path[0]}/${encodeURIComponent(path[1])}/${path[2]}`, {
      method: "POST",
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

