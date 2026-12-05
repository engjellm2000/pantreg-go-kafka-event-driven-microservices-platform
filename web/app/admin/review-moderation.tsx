"use client";

import Image from "next/image";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { RatingStars } from "@/components/ui/rating";

type PendingReview = {
  id: string;
  productId: string;
  rating: number;
  body: string;
  photos?: string[];
  createdAt?: string;
};

const reviewPhotoPattern = /^\/media\/reviews\/[A-Za-z0-9_-]{8,64}\.webp$/;

/**
 * Buyers' reviews waiting for moderation, oldest first. Approving publishes
 * the text and every photo with it, so the photos are shown here at a size
 * where their content can be judged.
 */
export function ReviewModeration() {
  const [reviews, setReviews] = useState<PendingReview[] | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const response = await fetch("/api/admin/reviews", { cache: "no-store" });
      const body = await response.json().catch(() => null) as { items?: PendingReview[] } | null;
      if (!response.ok || !Array.isArray(body?.items)) throw new Error();
      setError("");
      setReviews(body.items);
    } catch {
      setError("Vlerësimet për shqyrtim nuk u ngarkuan.");
    }
  }, []);

  useEffect(() => {
    let active = true;
    fetch("/api/admin/reviews", { cache: "no-store" })
      .then(async (response) => {
        const body = await response.json().catch(() => null) as { items?: PendingReview[] } | null;
        if (!active) return;
        if (!response.ok || !Array.isArray(body?.items)) setError("Vlerësimet për shqyrtim nuk u ngarkuan.");
        else setReviews(body.items);
      })
      .catch(() => { if (active) setError("Vlerësimet për shqyrtim nuk u ngarkuan."); });
    return () => { active = false; };
  }, []);

  async function decide(review: PendingReview, action: "approve" | "reject") {
    setBusy(review.id);
    setError("");
    try {
      const response = await fetch(`/api/admin/reviews/${encodeURIComponent(review.id)}/${action}`, { method: "POST" });
      if (!response.ok) {
        setError("Vendimi nuk u ruajt. Provo përsëri.");
        return;
      }
      await load();
    } finally {
      setBusy("");
    }
  }

  return <section>
    <h2 className="admin-section-heading">Vlerësime për shqyrtim</h2>
    {error && <p className="form-error" role="alert">{error}</p>}
    {reviews && reviews.length === 0 && <p className="detail-empty">Nuk ka vlerësime në pritje.</p>}
    {reviews && reviews.length > 0 && <div className="invoice-list">{reviews.map((review) => {
      const photos = (review.photos ?? []).filter((photo) => reviewPhotoPattern.test(photo));
      return <article className="invoice-card" key={review.id}>
        <div>
          <span className="invoice-status">{photos.length ? `VLERËSIM · ${photos.length} FOTO` : "VLERËSIM"}</span>
          <h3><RatingStars value={review.rating} size={14} /> <Link href={`/products/${encodeURIComponent(review.productId)}`}>{review.productId}</Link></h3>
          <p>{review.body}</p>
          {photos.length > 0 && <ul className="admin-review-photos" aria-label="Fotografitë e vlerësimit">
            {photos.map((photo, index) => <li key={photo}>
              <a href={photo} target="_blank" rel="noreferrer" aria-label={`Hap fotografinë ${index + 1} në madhësi të plotë`}>
                <Image src={photo} alt={`Fotografia ${index + 1} e vlerësimit`} width={160} height={160} sizes="160px" />
              </a>
            </li>)}
          </ul>}
          {photos.length > 0 && <p className="form-error">Kontrollo që fotografitë tregojnë produktin dhe nuk përmbajnë të dhëna personale; përndryshe refuzoje.</p>}
        </div>
        <div className="invoice-actions">
          <button className="outline-button" disabled={busy === review.id} onClick={() => void decide(review, "approve")}>Publiko</button>
          <button className="text-button" disabled={busy === review.id} onClick={() => void decide(review, "reject")}>Refuzo</button>
        </div>
      </article>;
    })}</div>}
  </section>;
}
