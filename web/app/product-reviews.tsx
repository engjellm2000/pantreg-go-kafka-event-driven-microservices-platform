"use client";

import Link from "next/link";
import { useEffect, useState } from "react";

type Review = {
  id: string;
  productId: string;
  rating: number;
  body: string;
  status: string;
};

export default function ProductReviews({ productId }: { productId: string }) {
  const [reviews, setReviews] = useState<Review[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    fetch(`/api/reviews?productId=${encodeURIComponent(productId)}`, { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("Vlerësimet nuk u ngarkuan.");
        const result = await response.json() as { items?: Review[] };
        if (active) setReviews(Array.isArray(result.items) ? result.items : []);
      })
      .catch(() => { if (active) setError("Vlerësimet nuk u ngarkuan. Provo ta rifreskosh faqen."); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [productId]);

  const average = reviews.length
    ? reviews.reduce((sum, review) => sum + review.rating, 0) / reviews.length
    : 0;

  return <section className="product-reviews" aria-labelledby="product-reviews-title">
    <div className="product-reviews-heading">
      <div>
        <h2 id="product-reviews-title">Vlerësimet e klientëve</h2>
        <p>Vlerësimet publikohen pas shqyrtimit.</p>
      </div>
      {reviews.length > 0 && <div className="product-rating-summary" aria-label={`${average.toFixed(1)} nga 5, ${reviews.length} vlerësime`}>
        <strong>{average.toFixed(1)}</strong><span aria-hidden="true">★</span><small>{reviews.length} {reviews.length === 1 ? "vlerësim" : "vlerësime"}</small>
      </div>}
    </div>
    {loading ? <p className="reviews-state" role="status">Po ngarkohen vlerësimet…</p>
      : error ? <p className="form-error" role="alert">{error}</p>
      : !reviews.length ? <div className="reviews-state"><p>Ende nuk ka vlerësime të publikuara për këtë produkt.</p><Link className="text-button" href="/account#vleresimet">Ke blerë këtë produkt? Lë një vlerësim nga llogaria jote.</Link></div>
      : <div className="product-review-list">{reviews.map((review) => <article className="product-review" key={review.id}>
        <p className="review-stars" aria-label={`${review.rating} nga 5 yje`}>{"★".repeat(review.rating)}{"☆".repeat(5 - review.rating)}</p>
        <p>{review.body}</p>
      </article>)}</div>}
  </section>;
}
