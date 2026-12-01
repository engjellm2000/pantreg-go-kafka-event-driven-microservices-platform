import { applyCorrelationHeaders } from "../../correlation";

const wishlistRequestTimeoutMs = 5_000;

function jsonError(error: string, status: number) {
  return Response.json({ error }, { status });
}

export async function PUT(
  request: Request,
  { params }: { params: Promise<{ productId: string }> },
) {
  return mutateWishlistItem(request, params, "PUT");
}

export async function DELETE(
  request: Request,
  { params }: { params: Promise<{ productId: string }> },
) {
  return mutateWishlistItem(request, params, "DELETE");
}

async function mutateWishlistItem(
  request: Request,
  params: Promise<{ productId: string }>,
  method: "PUT" | "DELETE",
) {
  const { productId } = await params;
  if (!productId.trim() || productId.length > 160) {
    return jsonError("A valid product ID is required.", 400);
  }
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/wishlists/${encodeURIComponent(productId)}`, {
      method,
      headers,
      cache: "no-store",
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(wishlistRequestTimeoutMs)]),
    });
    return new Response(response.body, {
      status: response.status,
      headers: response.headers.has("content-type")
        ? { "content-type": response.headers.get("content-type") ?? "application/json" }
        : undefined,
    });
  } catch {
    return jsonError("Wishlist is temporarily unavailable.", 503);
  }
}
