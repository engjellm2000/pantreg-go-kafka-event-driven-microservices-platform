"use client";

import { useCallback, useEffect, useState } from "react";
import { formatPrice } from "../format-price";

type PendingListing = {
  id: string;
  name: string;
  brandName?: string;
  merchantName: string;
  category: string;
  priceMinor: number;
  compareAtPriceMinor?: number | null;
  currency: string;
};

/**
 * New and edited seller listings waiting for review. An offer's "price before
 * the offer" is the seller's own claim, so it is shown prominently: approve
 * only when that price was really charged before.
 */
export function ListingReview() {
  const [listings, setListings] = useState<PendingListing[] | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    const response = await fetch("/api/admin/products", { cache: "no-store" });
    const body = await response.json().catch(() => null);
    if (!response.ok || !Array.isArray(body)) {
      setError("Listimet për shqyrtim nuk u ngarkuan.");
      return;
    }
    setError("");
    setListings(body as PendingListing[]);
  }, []);

  useEffect(() => {
    let active = true;
    fetch("/api/admin/products", { cache: "no-store" })
      .then(async (response) => {
        const body = await response.json().catch(() => null);
        if (!active) return;
        if (!response.ok || !Array.isArray(body)) setError("Listimet për shqyrtim nuk u ngarkuan.");
        else setListings(body as PendingListing[]);
      })
      .catch(() => { if (active) setError("Listimet për shqyrtim nuk u ngarkuan."); });
    return () => { active = false; };
  }, []);

  async function decide(listing: PendingListing, action: "approve" | "reject") {
    setBusy(listing.id);
    setError("");
    try {
      const response = await fetch(`/api/admin/products/${encodeURIComponent(listing.id)}/${action}`, { method: "POST" });
      if (!response.ok) {
        setError(response.status === 409 && action === "approve"
          ? "Shitësi duhet të jetë i miratuar para se listimi të publikohet."
          : "Vendimi nuk u ruajt. Provo përsëri.");
        return;
      }
      await load();
    } finally {
      setBusy("");
    }
  }

  return <section>
    <h2 className="admin-section-heading">Listime për shqyrtim</h2>
    {error && <p className="form-error" role="alert">{error}</p>}
    {listings && listings.length === 0 && <p className="detail-empty">Nuk ka listime në pritje.</p>}
    {listings && listings.length > 0 && <div className="invoice-list">{listings.map((listing) => {
      const compareAt = listing.compareAtPriceMinor ?? 0;
      const onOffer = compareAt > listing.priceMinor;
      return <article className="invoice-card" key={listing.id}>
        <div>
          <span className="invoice-status">{onOffer ? "OFERTË" : "LISTIM"}</span>
          <h3>{listing.name}</h3>
          <p>{listing.merchantName} · {listing.category}</p>
          <p>
            Çmimi: <strong>{formatPrice(listing.priceMinor, listing.currency)}</strong>
            {onOffer && <> · para ofertës <del>{formatPrice(compareAt, listing.currency)}</del> (−{Math.round((compareAt - listing.priceMinor) / compareAt * 100)}%)</>}
          </p>
          {onOffer && <p className="form-error">Kontrollo që çmimi para ofertës është aplikuar vërtet më parë; përndryshe refuzoje.</p>}
        </div>
        <div className="invoice-actions">
          <button className="outline-button" disabled={busy === listing.id} onClick={() => void decide(listing, "approve")}>Mirato</button>
          <button className="text-button" disabled={busy === listing.id} onClick={() => void decide(listing, "reject")}>Refuzo</button>
        </div>
      </article>;
    })}</div>}
  </section>;
}
