"use client";
import { useState } from "react";
import Link from "next/link";
import { useCart, type StoreProduct } from "./cart-provider";

export default function CartButton({
  product,
  compact = false,
  disabled = false,
}: {
  product?: StoreProduct;
  compact?: boolean;
  disabled?: boolean;
}) {
  const { addItem, itemCount, quantityFor } = useCart();
  const [currencyWarning, setCurrencyWarning] = useState("");

  if (compact && product) {
    const quantity = quantityFor(product.id);
    return (
      <div className="add-control">
        <button
          className="add"
          disabled={disabled}
          onClick={disabled ? undefined : async () => {
            try {
              const result = await addItem(product);
              if (result.added) {
                setCurrencyWarning("");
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
          {disabled
            ? "Jo në dispozicion"
            : quantity ? `Shto edhe një (${quantity})` : "Shto në shportë"}
        </button>
        {!disabled && currencyWarning && <span className="currency-warning-inline" role="alert">{currencyWarning}</span>}
      </div>
    );
  }

  return (
    <Link
      className="cart"
      href="/cart"
      aria-label={`Shiko shportën, ${itemCount} ${itemCount === 1 ? "artikull" : "artikuj"}`}
    >
      Shporta <span className="cart-count" aria-hidden="true">{itemCount}</span>
    </Link>
  );
}
