"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import CartButton from "./cart-button";
import type { StoreProduct } from "./cart-provider";

type Availability = "loading" | "available" | "unavailable" | "untracked" | "unknown";

export default function ProductAvailability({
  product,
  previewMode = false,
}: {
  product: StoreProduct;
  previewMode?: boolean;
}) {
  const [availability, setAvailability] = useState<Availability>(previewMode ? "unknown" : "loading");
  const [submitting, setSubmitting] = useState(false);
  const [subscribed, setSubscribed] = useState(false);
  const [loginRequired, setLoginRequired] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    if (previewMode) return;
    let active = true;
    fetch(`/api/stock?productId=${encodeURIComponent(product.id)}`, { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("availability-unavailable");
        const result = await response.json() as { tracked?: unknown; available?: unknown };
        if (active) setAvailability(result.tracked !== true
          ? "untracked"
          : result.available === true ? "available" : "unavailable");
      })
      .catch(() => { if (active) setAvailability("unknown"); });
    return () => { active = false; };
  }, [product.id, previewMode]);

  async function subscribe() {
    if (submitting) return;
    setSubmitting(true);
    setError("");
    setMessage("");
    setLoginRequired(false);
    try {
      const response = await fetch("/api/stock-alerts", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ productId: product.id }),
      });
      const result = await response.json() as { error?: string; status?: string };
      if (response.status === 401) {
        setLoginRequired(true);
        return;
      }
      if (response.status === 409 && result.error === "this product is already in stock") {
        setAvailability("available");
        setMessage("Produkti sapo u kthye në stok. Mund ta shtosh në shportë.");
        return;
      }
      if (!response.ok) throw new Error(result.error ?? "Njoftimi nuk u ruajt. Provo përsëri.");
      setSubscribed(true);
      setMessage("Do të të njoftojmë me emailin e verifikuar sapo produkti të kthehet në stok.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Njoftimi nuk u ruajt. Provo përsëri.");
    } finally {
      setSubmitting(false);
    }
  }

  if (availability === "loading") {
    return <p className="product-stock-loading" role="status">Po kontrollohet disponueshmëria…</p>;
  }
  const loginURL = `/login?next=${encodeURIComponent(`/products/${product.id}`)}`;
  const alertActions = subscribed
    ? <p className="product-stock-message" role="status">{message} <Link href="/account#njoftimet-e-stokut">Menaxho njoftimet</Link></p>
    : <button className="outline-button" type="button" onClick={subscribe} disabled={submitting}>
      {submitting ? "Po ruhet…" : "Njoftomë kur të kthehet"}
    </button>;
  const loginMessage = loginRequired && <p className="product-stock-message" role="alert">Hyr për ta lidhur njoftimin me emailin tënd të verifikuar. <Link href={loginURL}>Hyr në llogari</Link></p>;
  const errorMessage = error && <p className="form-error" role="alert">{error}</p>;

  if (availability === "available" || availability === "unknown" || availability === "untracked" || previewMode) {
    return <div className="product-purchase-control">
      {availability === "available" && <p className="product-stock-status available">Në stok</p>}
      {availability === "unknown" && !previewMode && <p className="product-stock-status unknown" role="status">Disponueshmëria nuk u kontrollua; porosia verifikohet përsëri gjatë blerjes.</p>}
      {availability === "untracked" && <p className="product-stock-status unknown" role="status">Stoku nuk është regjistruar ende; porosia verifikohet gjatë blerjes.</p>}
      {message && <p className="product-stock-message" role="status">{message}</p>}
      <CartButton product={product} compact disabled={previewMode} />
      {availability === "untracked" && <section className="product-stock-alert" aria-label="Njoftim për disponueshmërinë">
        <p>Njoftohu me emailin tënd të verifikuar kur produkti të jetë i disponueshëm.</p>
        {alertActions}
        {loginMessage}
        {errorMessage}
      </section>}
    </div>;
  }

  return <section className="product-stock-alert" aria-label="Njoftim për disponueshmërinë">
    <div>
      <p className="product-stock-status unavailable">Për momentin nuk është në stok</p>
      <p>Njoftohu me emailin tënd të verifikuar kur të kthehet.</p>
    </div>
    {alertActions}
    {loginMessage}
    {errorMessage}
  </section>;
}
