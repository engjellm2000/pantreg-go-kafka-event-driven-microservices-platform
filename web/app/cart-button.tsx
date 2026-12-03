"use client";
import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Check, ShoppingCart } from "@/components/icons";
import { toast } from "@/components/toast";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/cn";
import { useCart, type StoreProduct } from "./cart-provider";
import styles from "./cart-button.module.css";

export default function CartButton({
  product,
  compact = false,
  disabled = false,
  size = "md",
  className,
}: {
  product?: StoreProduct;
  compact?: boolean;
  disabled?: boolean;
  size?: "sm" | "md" | "lg";
  className?: string;
}) {
  const { addItem, itemCount, quantityFor, ready } = useCart();
  const router = useRouter();
  const [currencyWarning, setCurrencyWarning] = useState("");

  if (compact && product) {
    const quantity = quantityFor(product.id);
    return (
      <div className={cn(styles.addToCart, className)}>
        <Button
          variant={disabled ? "secondary" : "cta"}
          size={size}
          block
          disabled={disabled}
          onClick={disabled ? undefined : async () => {
            try {
              const result = await addItem(product);
              if (result.added) {
                setCurrencyWarning("");
                toast.success("U shtua në shportë", {
                  description: product.name,
                  action: { label: "Shiko shportën", onClick: () => router.push("/cart") },
                });
                return;
              }
              const currencies = result.currencies;
              setCurrencyWarning(currencies.length > 1
                ? "Shporta përmban produkte në monedha të ndryshme. Hiq artikujt në monedhë tjetër para se të shtosh këtë produkt."
                : `Shporta jote është në ${currencies[0] ?? "një monedhë tjetër"}. Hiq artikujt para se të shtosh këtë produkt në ${product.currency}.`);
            } catch {
              setCurrencyWarning("Nuk mundëm ta përditësojmë shportën. Provo përsëri.");
            }
          }}
          aria-label={disabled
            ? `Shtimi i ${product.name} në shportë nuk është i disponueshëm tani`
            : `Shto ${product.name} në shportë`}
        >
          {disabled ? null : quantity ? <Check aria-hidden="true" /> : <ShoppingCart aria-hidden="true" />}
          {disabled
            ? "Jo në dispozicion"
            : quantity ? `Shto edhe një (${quantity})` : "Shto në shportë"}
        </Button>
        {!disabled && currencyWarning && (
          <span className={styles.currencyWarning} role="alert">{currencyWarning}</span>
        )}
      </div>
    );
  }

  return (
    <Link
      className={styles.cartLink}
      href="/cart"
      aria-label={`Shiko shportën, ${itemCount} ${itemCount === 1 ? "artikull" : "artikuj"}`}
    >
      <span className={styles.cartIconWrap}>
        <ShoppingCart className={styles.cartIcon} aria-hidden="true" />
        {ready && itemCount > 0 && (
          <span
            className={styles.badge}
            aria-hidden="true"
          >
            {itemCount > 99 ? "99+" : itemCount}
          </span>
        )}
      </span>
      <span className={styles.cartLabel} aria-hidden="true">Shporta</span>
    </Link>
  );
}
