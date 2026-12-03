"use client";

import Link from "next/link";
import { FormEvent, useEffect, useState } from "react";
import { Star } from "@/components/icons";
import { RatingStars } from "@/components/ui/rating";
import { cn } from "@/lib/cn";
import { OrderLineThumbnail, type OrderLine } from "./order-lines";

type MyReview = { productId: string; reviewId?: string; rating?: number; body?: string; status: string };

const statusLabel: Record<string, string> = {
  PENDING: "Në shqyrtim",
  APPROVED: "U publikua",
  REJECTED: "Nuk u publikua",
};

function ReviewForm({ line, onSubmitted }: { line: OrderLine; onSubmitted: (review: MyReview) => void }) {
  const [rating, setRating] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const body = String(new FormData(event.currentTarget).get("body") ?? "").trim();
    if (!rating) {
      setError("Zgjidh një vlerësim nga 1 deri në 5 yje.");
      return;
    }
    if (body.length < 2) {
      setError("Shkruaj të paktën dy shkronja.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/reviews", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ productId: line.productId, rating, body }),
      });
      const result = await response.json() as { id?: string; rating?: number; body?: string; status?: string; error?: string };
      if (!response.ok || !result.id || !result.status) throw new Error(result.error ?? "Vlerësimi nuk u dërgua. Provo përsëri.");
      onSubmitted({ productId: line.productId, reviewId: result.id, rating: result.rating, body: result.body, status: result.status });
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Vlerësimi nuk u dërgua. Provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="mt-2 space-y-2" aria-busy={busy}>
      <fieldset>
        <legend className="sr-only">Vlerësimi për {line.name}</legend>
        <div className="flex gap-1" role="radiogroup" aria-label={`Vlerësimi për ${line.name}`}>
          {[1, 2, 3, 4, 5].map((value) => (
            <button
              key={value}
              type="button"
              role="radio"
              aria-checked={rating === value}
              aria-label={`${value} ${value === 1 ? "yll" : "yje"}`}
              onClick={() => setRating(value)}
              className="rounded-sm p-0.5 text-line-strong hover:text-star"
            >
              <Star className={cn("size-6", value <= rating && "fill-star text-star")} strokeWidth={1.5} aria-hidden="true" />
            </button>
          ))}
        </div>
      </fieldset>
      <label className="block">
        <span className="sr-only">Komenti për {line.name}</span>
        <textarea
          name="body"
          rows={2}
          maxLength={2000}
          placeholder="Si ishte produkti?"
          className="block w-full rounded-md border border-line-strong bg-surface px-3 py-2 text-[14px] text-ink placeholder:text-muted/80 focus:border-brand-600 focus:outline-none focus:ring-3 focus:ring-brand-600/15"
        />
      </label>
      {error && <p className="text-[12.5px] font-medium text-danger-600" role="alert">{error}</p>}
      <button type="submit" disabled={busy} className="inline-flex h-9 items-center rounded-md bg-brand-700 px-4 text-[13.5px] font-semibold text-white hover:bg-brand-800 disabled:opacity-60">
        {busy ? "Po dërgohet…" : "Dërgo vlerësimin"}
      </button>
    </form>
  );
}

/**
 * Review prompts on a delivered order. A product becomes reviewable once the
 * reviews service has seen the delivery (usually seconds after it), so lines
 * it does not know yet show a short note instead of a form.
 */
export default function OrderReviews({ lines }: { lines: OrderLine[] }) {
  const [mine, setMine] = useState<Map<string, MyReview> | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let active = true;
    fetch("/api/reviews", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("reviews unavailable");
        const result = await response.json() as { items?: MyReview[] };
        if (active) setMine(new Map((result.items ?? []).map((item) => [item.productId, item])));
      })
      .catch(() => { if (active) setFailed(true); });
    return () => { active = false; };
  }, []);

  if (failed || lines.length === 0) return null;

  return (
    <section className="mt-4 rounded-xl border border-line bg-surface px-5 py-4" aria-labelledby="order-reviews-title">
      <h2 id="order-reviews-title" className="text-[15px] font-bold text-ink">Vlerëso produktet</h2>
      <p className="text-[13px] text-muted">Vlerësimi yt ndihmon blerësit e tjerë. Publikohet pas shqyrtimit.</p>
      <ul className="mt-2 divide-y divide-line">
        {lines.map((line) => {
          const review = mine?.get(line.productId);
          return (
            <li key={line.productId} className="flex gap-3 py-3">
              <OrderLineThumbnail productId={line.productId} size={48} />
              <div className="min-w-0 flex-1">
                <Link href={`/products/${encodeURIComponent(line.productId)}`} className="text-[14px] font-medium text-ink hover:text-brand-700 hover:underline">
                  {line.name || line.productId}
                </Link>
                {mine === null ? (
                  <p className="mt-1 h-5 w-32 animate-pulse rounded bg-canvas" aria-hidden="true" />
                ) : !review ? (
                  <p className="mt-1 text-[13px] text-muted">Mund ta vlerësosh sapo të përfundojë regjistrimi i dorëzimit.</p>
                ) : review.status === "NOT_REVIEWED" ? (
                  <ReviewForm line={line} onSubmitted={(submitted) => setMine((current) => new Map(current ?? []).set(line.productId, submitted))} />
                ) : (
                  <p className="mt-1 flex items-center gap-2 text-[13px] text-muted">
                    <RatingStars value={review.rating ?? 0} size={14} />
                    {statusLabel[review.status] ?? review.status}
                  </p>
                )}
              </div>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
