"use client";

import Link from "next/link";
import { MessageSquareText } from "@/components/icons";
import { Alert, Skeleton } from "@/components/ui/primitives";
import { RatingStars } from "@/components/ui/rating";
import { PhotoStrip } from "./buyer-photos";
import { useProductReviews, type Review } from "./product-reviews-data";
import { useRatingSummary } from "./rating-summaries";
import styles from "./product-reviews.module.css";

function averageOf(reviews: Review[]) {
  return reviews.length ? reviews.reduce((sum, review) => sum + review.rating, 0) / reviews.length : 0;
}

function countLabel(count: number) {
  return `${count} ${count === 1 ? "vlerësim" : "vlerësime"}`;
}

/** Compact stars + count next to the product title; links to the reviews section. */
export function RatingSummary({ productId }: { productId: string }) {
  // Exact average and count across all approved reviews (the list below
  // loads only the most recent 50).
  const summary = useRatingSummary(productId);
  if (summary === undefined) return <Skeleton className={styles.summarySkeleton} />;
  if (!summary || summary.count === 0) {
    return <a href="#product-reviews-title" className={styles.noReviews}>Ende pa vlerësime</a>;
  }
  return (
    <a href="#product-reviews-title" className={styles.summaryLink}>
      <RatingStars value={summary.average} size={16} />
      <span className={styles.summaryAverage}>{summary.average.toFixed(1)}</span>
      <span className={styles.summaryCount}>({countLabel(summary.count)})</span>
    </a>
  );
}

export default function ProductReviews({ productId }: { productId: string }) {
  const { reviews, loading, error } = useProductReviews(productId);
  const summary = useRatingSummary(productId);
  // Average and count cover every approved review; the bars describe the
  // most recent reviews loaded below.
  const average = summary?.average ?? averageOf(reviews);
  const totalCount = summary?.count ?? reviews.length;
  const distribution = [5, 4, 3, 2, 1].map((stars) => ({
    stars,
    count: reviews.filter((review) => Math.round(review.rating) === stars).length,
  }));

  // Until the first review is published, one line replaces the score, the
  // empty bars and the empty list: a large block of zeros reads as "nobody
  // buys this".
  if (!loading && !error && reviews.length === 0 && !totalCount) {
    return (
      <section aria-labelledby="product-reviews-title" className={styles.section}>
        <h2 id="product-reviews-title" className={styles.title}>Vlerësimet e klientëve</h2>
        <div className={styles.emptyCompact}>
          <MessageSquareText className={styles.emptyCompactIcon} aria-hidden="true" />
          <p className={styles.emptyCompactText}>
            Ende pa vlerësime. Ke blerë këtë produkt? Bëhu i pari që e vlerëson.
          </p>
          <Link href="/account#vleresimet" className={styles.emptyCompactLink}>Shkruaj një vlerësim</Link>
        </div>
      </section>
    );
  }

  return (
    <section aria-labelledby="product-reviews-title" className={styles.section}>
      <h2 id="product-reviews-title" className={styles.title}>Vlerësimet e klientëve</h2>
      <p className={styles.intro}>Vlerësimet vijnë nga blerës dhe publikohen pas shqyrtimit.</p>
      <div className={styles.layout}>
        <div className={styles.overview}>
          {loading ? (
            <Skeleton className={styles.overviewSkeleton} />
          ) : (
            <>
              <div className={styles.score}>
                <span className={styles.average}>{totalCount ? average.toFixed(1) : "–"}</span>
                <span className={styles.outOf}>nga 5</span>
              </div>
              <RatingStars value={average} size={18} className={styles.stars} />
              <p className={styles.total}>{countLabel(totalCount)}</p>
              <ul className={styles.distribution} aria-label="Shpërndarja e vlerësimeve">
                {distribution.map(({ stars, count }) => (
                  <li key={stars} className={styles.bar}>
                    <span className={styles.barStars}>{stars}</span>
                    <span className={styles.track} aria-hidden="true">
                      <span className={styles.fill} style={{ width: reviews.length ? `${(count / reviews.length) * 100}%` : "0%" }} />
                    </span>
                    <span className={styles.barCount}>{count}</span>
                    <span className="sr-only">{`${count} me ${stars} yje`}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
          <Link href="/account#vleresimet" className={styles.writeLink}>
            Shkruaj një vlerësim
          </Link>
        </div>
        <div className={styles.listColumn}>
          {loading ? (
            <div className={styles.listSkeleton} role="status" aria-label="Po ngarkohen vlerësimet">
              <Skeleton className={styles.reviewSkeleton} />
              <Skeleton className={styles.reviewSkeleton} />
            </div>
          ) : error ? (
            <Alert tone="danger" role="alert">{error}</Alert>
          ) : !reviews.length ? (
            <div className={styles.empty}>
              <MessageSquareText className={styles.emptyIcon} aria-hidden="true" />
              <p className={styles.emptyTitle}>Ende nuk ka vlerësime të publikuara</p>
              <p className={styles.emptyText}>
                Ke blerë këtë produkt? <Link className={styles.emptyLink} href="/account#vleresimet">Lë një vlerësim nga llogaria jote.</Link>
              </p>
            </div>
          ) : (
            <ul className={styles.list}>
              {reviews.map((review) => (
                <li className={styles.review} key={review.id}>
                  <div className={styles.reviewHeader}>
                    <RatingStars value={review.rating} />
                    <span className={styles.verified}>Blerje e verifikuar</span>
                  </div>
                  <p className={styles.reviewBody}>{review.body}</p>
                  {review.photos && review.photos.length > 0 && (
                    <PhotoStrip size={64} label="Fotografitë e këtij vlerësimi"
                      photos={review.photos.map((url) => ({ url, rating: review.rating, body: review.body }))} />
                  )}
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </section>
  );
}
