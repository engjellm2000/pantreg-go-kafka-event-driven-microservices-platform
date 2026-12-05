"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { BellRing, CheckCircle2, Info, XCircle } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/primitives";
import CartButton from "./cart-button";
import MobileBuyBar from "./mobile-buy-bar";
import type { StoreProduct } from "./cart-provider";
import styles from "./product-availability.module.css";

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
  const buyButton = useRef<HTMLDivElement>(null);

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
        body: JSON.stringify({ productId: product.id, productName: product.name }),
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
    return (
      <div className={styles.stack} role="status" aria-label="Po kontrollohet disponueshmëria">
        <Skeleton className={styles.skeletonTitle} />
        <Skeleton className={styles.skeletonBar} />
      </div>
    );
  }
  const loginURL = `/login?next=${encodeURIComponent(`/products/${product.id}`)}`;
  const alertActions = subscribed
    ? (
      <p className={styles.success} role="status">
        {message} <Link className={styles.inlineLink} href="/account#njoftimet-e-stokut">Menaxho njoftimet</Link>
      </p>
    )
    : (
      <Button variant="secondary" block onClick={subscribe} disabled={submitting}>
        <BellRing aria-hidden="true" />
        {submitting ? "Po ruhet…" : "Njoftomë kur të kthehet"}
      </Button>
    );
  const loginMessage = loginRequired && (
    <p className={styles.warning} role="alert">
      Hyr për ta lidhur njoftimin me emailin tënd të verifikuar.{" "}
      <Link className={styles.inlineLink} href={loginURL}>Hyr në llogari</Link>
    </p>
  );
  const errorMessage = error && <p className={styles.error} role="alert">{error}</p>;

  if (availability === "available" || availability === "unknown" || availability === "untracked" || previewMode) {
    return (
      <div className={styles.stack}>
        {availability === "available" && (
          <p className={styles.inStock}>
            <CheckCircle2 className={styles.statusIcon} aria-hidden="true" /> Në stok
          </p>
        )}
        {availability === "unknown" && !previewMode && (
          <p className={styles.note} role="status">
            <Info className={styles.noteIcon} aria-hidden="true" />
            Disponueshmëria nuk u kontrollua; porosia verifikohet përsëri gjatë blerjes.
          </p>
        )}
        {availability === "untracked" && (
          <p className={styles.note} role="status">
            <Info className={styles.noteIcon} aria-hidden="true" />
            Stoku nuk është regjistruar ende; porosia verifikohet gjatë blerjes.
          </p>
        )}
        {message && <p className={styles.success} role="status">{message}</p>}
        <div ref={buyButton}>
          <CartButton product={product} compact disabled={previewMode} size="lg" />
        </div>
        {!previewMode && <MobileBuyBar product={product} target={buyButton} />}
        {availability === "untracked" && (
          <section className={styles.alertBox} aria-label="Njoftim për disponueshmërinë">
            <p className={styles.alertText}>Njoftohu me emailin tënd të verifikuar kur produkti të jetë i disponueshëm.</p>
            {alertActions}
            {loginMessage}
            {errorMessage}
          </section>
        )}
      </div>
    );
  }

  return (
    <section className={styles.stack} aria-label="Njoftim për disponueshmërinë">
      <div>
        <p className={styles.outOfStock}>
          <XCircle className={styles.statusIcon} aria-hidden="true" /> Për momentin nuk është në stok
        </p>
        <p className={styles.hint}>Njoftohu me emailin tënd të verifikuar kur të kthehet.</p>
      </div>
      {alertActions}
      {loginMessage}
      {errorMessage}
    </section>
  );
}
