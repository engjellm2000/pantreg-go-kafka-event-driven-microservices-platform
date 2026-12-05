"use client";

import { useEffect } from "react";
import { trackProductInteraction } from "./product-interactions";
import { whenIdle } from "./when-idle";

/** Counts this product page view for the seller's statistics, once the page is idle. */
export default function ProductViewTracker({ productId }: { productId: string }) {
  useEffect(() => whenIdle(() => trackProductInteraction(productId, "view")), [productId]);
  return null;
}
