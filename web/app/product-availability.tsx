"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { BellRing, CheckCircle2, Info, XCircle } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/primitives";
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
    return (
      <div className="space-y-3" role="status" aria-label="Po kontrollohet disponueshmëria">
        <Skeleton className="h-5 w-32" />
        <Skeleton className="h-12 w-full" />
      </div>
    );
  }
  const loginURL = `/login?next=${encodeURIComponent(`/products/${product.id}`)}`;
  const alertActions = subscribed
    ? (
      <p className="text-[13.5px] text-success-700" role="status">
        {message} <Link className="font-semibold underline" href="/account#njoftimet-e-stokut">Menaxho njoftimet</Link>
      </p>
    )
    : (
      <Button variant="secondary" block onClick={subscribe} disabled={submitting}>
        <BellRing aria-hidden="true" />
        {submitting ? "Po ruhet…" : "Njoftomë kur të kthehet"}
      </Button>
    );
  const loginMessage = loginRequired && (
    <p className="text-[13px] text-warning-600" role="alert">
      Hyr për ta lidhur njoftimin me emailin tënd të verifikuar.{" "}
      <Link className="font-semibold underline" href={loginURL}>Hyr në llogari</Link>
    </p>
  );
  const errorMessage = error && <p className="text-[13px] font-medium text-danger-600" role="alert">{error}</p>;

  if (availability === "available" || availability === "unknown" || availability === "untracked" || previewMode) {
    return (
      <div className="space-y-3">
        {availability === "available" && (
          <p className="flex items-center gap-2 text-[14px] font-semibold text-success-700">
            <CheckCircle2 className="size-[18px]" aria-hidden="true" /> Në stok
          </p>
        )}
        {availability === "unknown" && !previewMode && (
          <p className="flex items-start gap-2 text-[13px] text-muted" role="status">
            <Info className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            Disponueshmëria nuk u kontrollua; porosia verifikohet përsëri gjatë blerjes.
          </p>
        )}
        {availability === "untracked" && (
          <p className="flex items-start gap-2 text-[13px] text-muted" role="status">
            <Info className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            Stoku nuk është regjistruar ende; porosia verifikohet gjatë blerjes.
          </p>
        )}
        {message && <p className="text-[13.5px] text-success-700" role="status">{message}</p>}
        <CartButton product={product} compact disabled={previewMode} size="lg" />
        {availability === "untracked" && (
          <section className="space-y-2 rounded-md border border-line bg-canvas p-3" aria-label="Njoftim për disponueshmërinë">
            <p className="text-[13px] text-ink-soft">Njoftohu me emailin tënd të verifikuar kur produkti të jetë i disponueshëm.</p>
            {alertActions}
            {loginMessage}
            {errorMessage}
          </section>
        )}
      </div>
    );
  }

  return (
    <section className="space-y-3" aria-label="Njoftim për disponueshmërinë">
      <div>
        <p className="flex items-center gap-2 text-[14px] font-semibold text-danger-600">
          <XCircle className="size-[18px]" aria-hidden="true" /> Për momentin nuk është në stok
        </p>
        <p className="mt-1 text-[13px] text-muted">Njoftohu me emailin tënd të verifikuar kur të kthehet.</p>
      </div>
      {alertActions}
      {loginMessage}
      {errorMessage}
    </section>
  );
}
