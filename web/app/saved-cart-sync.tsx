"use client";

import { useEffect, useRef } from "react";
import { useCart } from "./cart-provider";
import { useFavorites } from "./favorites-provider";

/**
 * Copies a signed-in shopper's cart to the server a moment after it changes,
 * so the cart service can send one reminder if it is left for a while. The
 * cart itself stays in the browser; guests' carts are never sent.
 */
export default function SavedCartSync() {
  const { items, ready } = useCart();
  const { authStatus } = useFavorites();
  const lastSent = useRef<string | null>(null);

  useEffect(() => {
    if (!ready || authStatus !== "authenticated") return;
    const lines = items.map(({ product, quantity }) => ({ productId: product.id, name: product.name, quantity })).slice(0, 50);
    const body = JSON.stringify({ lines });
    if (body === lastSent.current) return;
    const timer = window.setTimeout(() => {
      fetch("/api/carts/saved", { method: "PUT", headers: { "content-type": "application/json" }, body, keepalive: true })
        .then((response) => { if (response.ok) lastSent.current = body; })
        .catch(() => {});
    }, 1500);
    return () => window.clearTimeout(timer);
  }, [items, ready, authStatus]);

  return null;
}
