"use client";

import Link from "next/link";
import { useState } from "react";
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
  const className = `favorite-button${compact ? " compact" : ""}${saved ? " saved" : ""}`;
  if (authStatus === "guest") {
    return (
      <Link
        className={className}
        href="/login?next=%2Faccount%23te-ruajtura"
        aria-label={`Hyr për të ruajtur ${product.name} te lista e dëshirave`}
        title="Vetëm për llogari të regjistruara"
      >
        <span aria-hidden="true">♡</span>
        {!compact && <span>Hyr për ta ruajtur</span>}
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
      <span aria-hidden="true">{saved ? "♥" : "♡"}</span>
      {!compact && <span>{saved ? "U ruajt" : "Ruaje"}</span>}
    </button>
    {saveFailed && <small className="favorite-action-error" role="status">Lista nuk u përditësua. Provo përsëri.</small>}
  </>;
}
