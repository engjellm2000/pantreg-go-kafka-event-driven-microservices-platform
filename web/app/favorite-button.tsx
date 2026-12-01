"use client";

import Link from "next/link";
import { useState } from "react";
import { Heart } from "lucide-react";
import { cn } from "@/lib/cn";
import type { StoreProduct } from "./cart-provider";
import { useFavorites } from "./favorites-provider";

export default function FavoriteButton({
  product,
  compact = false,
}: {
  product: StoreProduct;
  compact?: boolean;
}) {
  const { isFavorite, toggleFavorite, ready, authStatus, pendingIds } = useFavorites();
  const [saveFailed, setSaveFailed] = useState(false);
  const saved = isFavorite(product.id);
  const pending = pendingIds.includes(product.id);
  const className = cn(
    "inline-flex items-center justify-center gap-2 font-semibold transition-colors disabled:opacity-60",
    compact
      ? "size-9 rounded-full border border-line bg-surface/95 text-ink-soft shadow-card hover:text-cta-600"
      : "h-12 rounded-md border border-line-strong bg-surface px-4 text-[14px] text-ink hover:border-ink-soft",
    saved && "text-cta-600",
  );
  const icon = <Heart className={cn(compact ? "size-[18px]" : "size-5", saved && "fill-current")} aria-hidden="true" />;

  if (authStatus === "guest") {
    return (
      <Link
        className={className}
        href="/login?next=%2Faccount%23te-ruajtura"
        aria-label={`Hyr për të ruajtur ${product.name} te lista e dëshirave`}
        title="Vetëm për llogari të regjistruara"
      >
        {icon}
        {!compact && <span>Ruaje</span>}
      </Link>
    );
  }

  return <>
    <button
      className={className}
      type="button"
      disabled={!ready || authStatus !== "authenticated" || pending}
      aria-pressed={saved}
      aria-label={authStatus === "error"
        ? "Nuk u verifikua hyrja; provo përsëri"
        : pending ? `Po përditësohet lista për ${product.name}`
          : saved ? `Hiq ${product.name} nga dëshirat` : `Ruaj ${product.name} te dëshirat`}
      onClick={async () => setSaveFailed(!await toggleFavorite(product))}
    >
      {icon}
      {!compact && <span>{saved ? "U ruajt" : "Ruaje"}</span>}
    </button>
    {saveFailed && <small className="text-[12px] font-medium text-danger-600" role="status">Lista nuk u përditësua. Provo përsëri.</small>}
  </>;
}
