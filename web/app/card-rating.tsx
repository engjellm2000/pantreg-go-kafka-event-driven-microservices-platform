"use client";

import { RatingStars } from "@/components/ui/rating";
import { useRatingSummary } from "./rating-summaries";

/** Stars and review count on a product card; keeps its height while loading. */
export default function CardRating({ productId }: { productId: string }) {
  const summary = useRatingSummary(productId);
  return (
    <div className="flex h-[18px] items-center gap-1.5 text-[12.5px]">
      {summary && summary.count > 0 && (
        <>
          <RatingStars value={summary.average} size={13} />
          <span className="tabular font-semibold text-ink-soft">{summary.average.toFixed(1)}</span>
          <span className="tabular text-muted">({summary.count})</span>
        </>
      )}
    </div>
  );
}
