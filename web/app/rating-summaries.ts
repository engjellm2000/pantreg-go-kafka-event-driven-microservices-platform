"use client";

import { useEffect, useState } from "react";
import { whenIdle } from "./when-idle";

export type RatingSummaryValue = { average: number; count: number };

// Cards on a page each ask for their product's rating; the requests are
// combined into one /api/reviews/summary call (chunks of 60), sent once the
// browser is idle: stars can wait until the page has loaded.
const cache = new Map<string, Promise<RatingSummaryValue | null>>();
let pending = new Map<string, (value: RatingSummaryValue | null) => void>();
let scheduled = false;

function flush() {
  scheduled = false;
  const batch = pending;
  pending = new Map();
  const ids = [...batch.keys()];
  for (let start = 0; start < ids.length; start += 60) {
    const chunk = ids.slice(start, start + 60);
    fetch(`/api/reviews/summary?ids=${encodeURIComponent(chunk.join(","))}`)
      .then(async (response) => (response.ok ? await response.json() as { items?: { productId: string; average: number; count: number }[] } : { items: [] }))
      .catch(() => ({ items: [] as { productId: string; average: number; count: number }[] }))
      .then(({ items = [] }) => {
        const found = new Map(items.map((item) => [item.productId, { average: item.average, count: item.count }]));
        for (const id of chunk) batch.get(id)?.(found.get(id) ?? null);
      });
  }
}

export function ratingSummary(productId: string): Promise<RatingSummaryValue | null> {
  let request = cache.get(productId);
  if (!request) {
    request = new Promise((resolve) => {
      pending.set(productId, resolve);
      if (!scheduled) {
        scheduled = true;
        whenIdle(flush);
      }
    });
    cache.set(productId, request);
  }
  return request;
}

/** undefined while loading, null when the product has no approved reviews. */
export function useRatingSummary(productId: string) {
  const [value, setValue] = useState<RatingSummaryValue | null | undefined>(undefined);
  useEffect(() => {
    let active = true;
    void ratingSummary(productId).then((result) => { if (active) setValue(result); });
    return () => { active = false; };
  }, [productId]);
  return value;
}
