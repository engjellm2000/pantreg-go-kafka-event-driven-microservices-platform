/**
 * Counts a product page view or an add-to-cart for the seller's statistics.
 * Each is sent at most once per browser session and product, and carries only
 * the product and the kind: nothing identifies the shopper. Uses sendBeacon,
 * so it never delays the page or a navigation.
 */
const sentKey = "shopclass-interactions";

export function trackProductInteraction(productId: string, kind: "view" | "cart") {
  if (typeof window === "undefined" || !productId) return;
  const key = `${kind}:${productId}`;
  try {
    const sent: string[] = JSON.parse(window.sessionStorage.getItem(sentKey) ?? "[]");
    if (sent.includes(key)) return;
    window.sessionStorage.setItem(sentKey, JSON.stringify([...sent, key].slice(-200)));
  } catch {
    // Without session storage the signal is still sent; at worst it is counted twice.
  }
  const body = JSON.stringify({ productId, kind });
  const queued = typeof navigator.sendBeacon === "function" &&
    navigator.sendBeacon("/api/analytics/interactions", new Blob([body], { type: "application/json" }));
  if (!queued) {
    void fetch("/api/analytics/interactions", {
      method: "POST", body, keepalive: true, headers: { "content-type": "application/json" },
    }).catch(() => undefined);
  }
}
