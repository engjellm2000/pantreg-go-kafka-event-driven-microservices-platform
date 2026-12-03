"use client";

import { RatingStars } from "@/components/ui/rating";
import { useRatingSummary } from "./rating-summaries";
import styles from "./card-rating.module.css";

/** Stars and review count on a product card; keeps its height while loading. */
export default function CardRating({ productId }: { productId: string }) {
  const summary = useRatingSummary(productId);
  return (
    <div className={styles.rating}>
      {summary && summary.count > 0 && (
        <>
          <RatingStars value={summary.average} size={13} />
          <span className={styles.average}>{summary.average.toFixed(1)}</span>
          <span className={styles.count}>({summary.count})</span>
        </>
      )}
    </div>
  );
}
