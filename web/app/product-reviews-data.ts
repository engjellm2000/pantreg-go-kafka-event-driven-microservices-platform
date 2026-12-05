"use client";

import { useEffect, useState } from "react";

export type Review = {
  id: string;
  productId: string;
  rating: number;
  body: string;
  status: string;
  /** Buyer's photos, shown once the review is approved. */
  photos?: string[];
};

export type ReviewState = { reviews: Review[]; loading: boolean; error: string };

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

export function useProductReviews(productId: string): ReviewState {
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
