"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { MessageSquareText } from "@/components/icons";
import { Alert, Skeleton } from "@/components/ui/primitives";
import { RatingStars } from "@/components/ui/rating";
import { useRatingSummary } from "./rating-summaries";

type Review = {
  id: string;
  productId: string;
  rating: number;
  body: string;
  status: string;
};

type ReviewState = { reviews: Review[]; loading: boolean; error: string };

// One request per product per page view, shared by the rating summary and the review list.
const reviewRequests = new Map<string, Promise<Review[]>>();

function loadReviews(productId: string) {
  let request = reviewRequests.get(productId);
  if (!request) {
    request = fetch(`/api/reviews?productId=${encodeURIComponent(productId)}`, { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("Vlerësimet nuk u ngarkuan.");
        const result = await response.json() as { items?: Review[] };
        return Array.isArray(result.items) ? result.items : [];
      });
    request.catch(() => reviewRequests.delete(productId));
    reviewRequests.set(productId, request);
  }
  return request;
}

function useProductReviews(productId: string): ReviewState {
  const [state, setState] = useState<ReviewState>({ reviews: [], loading: true, error: "" });
  useEffect(() => {
    let active = true;
    loadReviews(productId)
      .then((reviews) => { if (active) setState({ reviews, loading: false, error: "" }); })
      .catch(() => { if (active) setState({ reviews: [], loading: false, error: "Vlerësimet nuk u ngarkuan. Provo ta rifreskosh faqen." }); });
    return () => { active = false; };
  }, [productId]);
  return state;
}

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
  if (summary === undefined) return <Skeleton className="h-5 w-40" />;
  if (!summary || summary.count === 0) {
    return <a href="#product-reviews-title" className="text-[13px] text-muted hover:text-brand-700 hover:underline">Ende pa vlerësime</a>;
  }
  return (
    <a href="#product-reviews-title" className="inline-flex items-center gap-2 text-[13.5px] hover:underline">
      <RatingStars value={summary.average} size={16} />
      <span className="tabular font-semibold text-ink">{summary.average.toFixed(1)}</span>
      <span className="text-brand-700">({countLabel(summary.count)})</span>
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

  return (
    <section aria-labelledby="product-reviews-title" className="scroll-mt-40">
      <h2 id="product-reviews-title" className="text-xl font-bold tracking-tight text-ink">Vlerësimet e klientëve</h2>
      <p className="mt-0.5 text-[13.5px] text-muted">Vlerësimet vijnë nga blerës dhe publikohen pas shqyrtimit.</p>
      <div className="mt-5 grid gap-6 md:grid-cols-[260px_minmax(0,1fr)]">
        <div className="rounded-lg border border-line bg-canvas p-5">
          {loading ? (
            <Skeleton className="h-24 w-full" />
          ) : (
            <>
              <div className="flex items-end gap-2">
                <span className="tabular text-4xl font-extrabold text-ink">{totalCount ? average.toFixed(1) : "–"}</span>
                <span className="pb-1.5 text-[13px] text-muted">nga 5</span>
              </div>
              <RatingStars value={average} size={18} className="mt-1" />
              <p className="mt-1 text-[13px] text-muted">{countLabel(totalCount)}</p>
              <ul className="mt-4 space-y-1.5" aria-label="Shpërndarja e vlerësimeve">
                {distribution.map(({ stars, count }) => (
                  <li key={stars} className="flex items-center gap-2 text-[12.5px] text-ink-soft">
                    <span className="tabular w-3">{stars}</span>
                    <span className="h-2 flex-1 overflow-hidden rounded-full bg-line" aria-hidden="true">
                      <span className="block h-full rounded-full bg-star" style={{ width: reviews.length ? `${(count / reviews.length) * 100}%` : "0%" }} />
                    </span>
                    <span className="tabular w-6 text-right text-muted">{count}</span>
                    <span className="sr-only">{`${count} me ${stars} yje`}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
          <Link href="/account#vleresimet" className="mt-5 inline-flex h-10 w-full items-center justify-center rounded-md border border-line-strong bg-surface text-[14px] font-semibold text-ink hover:border-ink-soft">
            Shkruaj një vlerësim
          </Link>
        </div>
        <div className="min-w-0">
          {loading ? (
            <div className="space-y-3" role="status" aria-label="Po ngarkohen vlerësimet">
              <Skeleton className="h-20 w-full" />
              <Skeleton className="h-20 w-full" />
            </div>
          ) : error ? (
            <Alert tone="danger" role="alert">{error}</Alert>
          ) : !reviews.length ? (
            <div className="flex flex-col items-center rounded-lg border border-dashed border-line-strong px-6 py-10 text-center">
              <MessageSquareText className="size-8 text-line-strong" aria-hidden="true" />
              <p className="mt-3 text-[14.5px] font-semibold text-ink">Ende nuk ka vlerësime të publikuara</p>
              <p className="mt-1 text-[13.5px] text-muted">
                Ke blerë këtë produkt? <Link className="font-semibold text-brand-700 hover:underline" href="/account#vleresimet">Lë një vlerësim nga llogaria jote.</Link>
              </p>
            </div>
          ) : (
            <ul className="divide-y divide-line rounded-lg border border-line bg-surface">
              {reviews.map((review) => (
                <li className="p-4 sm:p-5" key={review.id}>
                  <div className="flex items-center gap-2">
                    <RatingStars value={review.rating} />
                    <span className="text-[12.5px] font-medium text-success-700">Blerje e verifikuar</span>
                  </div>
                  <p className="mt-2 whitespace-pre-line text-[14.5px] leading-relaxed text-ink-soft">{review.body}</p>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </section>
  );
}
