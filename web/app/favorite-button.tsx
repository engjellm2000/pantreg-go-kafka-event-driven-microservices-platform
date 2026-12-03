"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useState } from "react";
import { Heart } from "@/components/icons";
import { cn } from "@/lib/cn";
import type { StoreProduct } from "./cart-provider";
import { rememberPendingFavorite, useFavorites } from "./favorites-provider";

export default function FavoriteButton({
  product,
  compact = false,
}: {
  product: StoreProduct;
  compact?: boolean;
}) {
  const { isFavorite, toggleFavorite, ready, authStatus, pendingIds } = useFavorites();
  const pathname = usePathname();
  const router = useRouter();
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
    // Remember the product and come back to this page after signing in; the
    // favorites provider then saves it.
    return (
      <Link
        className={className}
        href={`/login?next=${encodeURIComponent(pathname)}`}
        onClick={(event) => {
          rememberPendingFavorite(product.id);
          if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
          event.preventDefault();
          router.push(`/login?next=${encodeURIComponent(window.location.pathname + window.location.search)}`);
        }}
        aria-label={`Hyr për të ruajtur ${product.name} te lista e dëshirave`}
        title="Hyr dhe produkti ruhet te lista e dëshirave"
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
