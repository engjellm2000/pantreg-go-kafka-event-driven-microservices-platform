"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { RotateCw } from "@/components/icons";
import { toast } from "@/components/toast";
import { cn } from "@/lib/cn";
import { useCart, type StoreProduct } from "./cart-provider";
import { clientProduct } from "./client-product";
import type { OrderLine } from "./order-lines";
import styles from "./buy-again.module.css";

function isProduct(value: unknown): value is StoreProduct {
  if (!value || typeof value !== "object") return false;
  const product = value as Record<string, unknown>;
  return typeof product.id === "string" && typeof product.name === "string" &&
    typeof product.priceMinor === "number" && typeof product.currency === "string" &&
    typeof product.merchantName === "string" && typeof product.category === "string" &&
    (product.merchantType === "OWN" || product.merchantType === "PARTNER");
}

/**
 * Puts an earlier order's products back in the cart at today's price and
 * availability (the catalogue, not the order snapshot). Products that are no
 * longer sold are skipped and named.
 */
export default function BuyAgainButton({ lines, className }: { lines: OrderLine[]; className?: string }) {
  const router = useRouter();
  const { restoreItem } = useCart();
  const [busy, setBusy] = useState(false);

  async function buyAgain() {
    if (busy || lines.length === 0) return;
    setBusy(true);
    const unavailable: string[] = [];
    let added = 0;
    for (const line of lines) {
      try {
        const response = await fetch(`/api/products/${encodeURIComponent(line.productId)}`);
        const product: unknown = response.ok ? await response.json() : null;
        if (!isProduct(product) || !(await restoreItem(clientProduct(product), line.quantity))) {
          unavailable.push(line.name || line.productId);
          continue;
        }
        added += line.quantity;
      } catch {
        unavailable.push(line.name || line.productId);
      }
    }
    setBusy(false);
    if (added === 0) {
      toast.error("Produktet e kësaj porosie nuk janë më në shitje.");
      return;
    }
    toast.success(`${added} ${added === 1 ? "artikull u shtua" : "artikuj u shtuan"} në shportë`, {
      description: unavailable.length ? `Nuk janë më në shitje: ${unavailable.join(", ")}` : "Me çmimet e sotme.",
    });
    router.push("/cart");
  }

  return (
    <button
      type="button"
      onClick={() => void buyAgain()}
      disabled={busy || lines.length === 0}
      className={cn("outline-button", className)}
    >
      <RotateCw className={cn(styles.icon, busy && styles.spinning)} aria-hidden="true" />
      {busy ? "Po shtohet…" : "Blej përsëri"}
    </button>
  );
}
