"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import CartButton from "../cart-button";
import { useCart, type StoreProduct } from "../cart-provider";
import { formatPrice } from "../format-price";
import ProductArtwork from "../product-artwork";
import { FREE_DELIVERY_THRESHOLD_MINOR, getDeliveryAmounts } from "../delivery";
import { useFavorites } from "../favorites-provider";
import ProductIdentity from "../product-identity";
import { PriceReferenceNote } from "../product-price";

export default function CartPage() {
  const { items, subtotal, hasMixedCurrencies, ready, storageAvailable, adjustQuantity, removeItem, restoreItem } = useCart();
  const { authStatus } = useFavorites();
  const deliveryAmounts = subtotal === null ? null : getDeliveryAmounts(subtotal);
  const [mutationError, setMutationError] = useState("");
  const [removedItem, setRemovedItem] = useState<{ product: StoreProduct; quantity: number } | null>(null);
  const undoTimer = useRef<number | null>(null);

  useEffect(() => () => {
    if (undoTimer.current !== null) window.clearTimeout(undoTimer.current);
  }, []);

  function runCartMutation(mutation: Promise<void>) {
    setMutationError("");
    void mutation.catch(() => setMutationError("Nuk mundëm ta përditësojmë shportën. Provo përsëri."));
  }

  async function removeCartLine(product: StoreProduct, quantity: number) {
    setMutationError("");
    try {
      await removeItem(product.id);
      setRemovedItem({ product, quantity });
      if (undoTimer.current !== null) window.clearTimeout(undoTimer.current);
      undoTimer.current = window.setTimeout(() => setRemovedItem(null), 8_000);
    } catch {
      setMutationError("Nuk mundëm ta përditësojmë shportën. Provo përsëri.");
    }
  }

  async function undoRemove() {
    if (!removedItem) return;
    try {
      const restored = await restoreItem(removedItem.product, removedItem.quantity);
      if (!restored) {
        setMutationError("Produktin nuk mund ta rikthejmë sepse shporta përmban një monedhë tjetër.");
      } else {
        setRemovedItem(null);
        if (undoTimer.current !== null) window.clearTimeout(undoTimer.current);
        undoTimer.current = null;
      }
    } catch {
      setMutationError("Nuk mundëm ta rikthenim artikullin. Provo sërish.");
    }
  }

  return (
    <main className="cart-page">
      <section className="cart-content" aria-labelledby="cart-title">
        <h1 id="cart-title">Shporta</h1>

        {!storageAvailable && (
          <p className="storage-warning" role="status">
            Shporta nuk mund të ruhet në këtë shfletues. Artikujt mbeten të dukshëm derisa ta mbyllësh faqen.
          </p>
        )}
        {mutationError && <p className="currency-warning" role="alert">{mutationError}</p>}

        {!ready ? (
          <p className="cart-loading" role="status">Po ngarkojmë shportën...</p>
        ) : items.length === 0 ? (
          <div className="empty-cart">
            <span className="empty-mark" aria-hidden="true">◒</span>
            <h2>Shporta jote është bosh</h2>
            <p>Zbulo produktet e ShopClass dhe partnerëve tanë.</p>
            <Link className="button" href="/search">Shiko produktet</Link>
          </div>
        ) : (
          <div className="cart-layout">
            <div className="cart-lines" aria-label="Artikujt në shportë">
              {items.map(({ product, quantity }) => (
                <article className="cart-line" key={product.id}>
                  <div className="cart-line-art"><ProductArtwork product={product} /></div>
                  <div className="cart-line-info">
                    <small>{product.category}</small>
                    <h2>{product.name}</h2>
                    <ProductIdentity product={product} compact />
                    <PriceReferenceNote product={product} />
                    <div className="line-actions">
                      <div className="quantity-control" role="group" aria-label={`Sasia e ${product.name}`}>
                        <button
                          type="button"
                          aria-label={`Zvogëlo sasinë e ${product.name}`}
                          disabled={quantity <= 1}
                          onClick={() => runCartMutation(adjustQuantity(product.id, -1))}
                        >
                          −
                        </button>
                        <output aria-live="polite">{quantity}</output>
                        <button
                          type="button"
                          aria-label={`Rrit sasinë e ${product.name}`}
                          disabled={quantity >= 99}
                          onClick={() => runCartMutation(adjustQuantity(product.id, 1))}
                        >
                          +
                        </button>
                      </div>
                      <button
                        className="text-button remove-button"
                        type="button"
                        onClick={() => void removeCartLine(product, quantity)}
                      >
                        Hiq
                      </button>
                    </div>
                  </div>
                  <strong className="line-price">{formatPrice(product.priceMinor * quantity, product.currency)}</strong>
                </article>
              ))}
            </div>

            <aside className="order-summary" aria-labelledby="summary-title">
              <h2 id="summary-title">Përmbledhja</h2>
              {hasMixedCurrencies ? (
                <p className="currency-warning" role="alert">
                  Shporta përmban produkte në monedha të ndryshme. Hiq produktet në monedhë tjetër për të parë një total të saktë dhe për të vazhduar.
                </p>
              ) : (
                <>
                  <div className="summary-row">
                    <span>Nëntotali</span>
                    <strong>{formatPrice(subtotal ?? 0, items[0]?.product.currency ?? "EUR")}</strong>
                  </div>
                  <p className="delivery-progress">
                    {deliveryAmounts?.remainingForFreeDeliveryMinor === 0
                      ? "Urime, përfiton dërgesë falas."
                      : `Edhe ${formatPrice(deliveryAmounts?.remainingForFreeDeliveryMinor ?? 0, items[0]?.product.currency ?? "EUR")} për dërgesë falas.`}
                  </p>
                  <div
                    className="progress-track"
                    role="progressbar"
                    aria-label="Përparimi drejt dërgesës falas"
                    aria-valuemin={0}
                    aria-valuemax={FREE_DELIVERY_THRESHOLD_MINOR}
                    aria-valuenow={Math.min(subtotal ?? 0, FREE_DELIVERY_THRESHOLD_MINOR)}
                  >
                    <span style={{ transform: `scaleX(${Math.min(1, (subtotal ?? 0) / FREE_DELIVERY_THRESHOLD_MINOR)})` }} />
                  </div>
                  <p className="checkout-note">
                    Pagesa bëhet në mjedisin e sigurt të bankës ose me para në dorë gjatë dorëzimit.
                  </p>
                  <div className="checkout-actions">
                    <Link className="button continue-button" href="/checkout">Vazhdo te pagesa <span aria-hidden="true">→</span></Link>
                    <Link
                      className="cart-wishlist-link"
                      href={authStatus === "authenticated"
                        ? "/account#te-ruajtura"
                        : "/login?next=%2Faccount%23te-ruajtura"}
                    >
                      {authStatus === "authenticated"
                        ? "Dëshirat"
                        : authStatus === "error" ? "Hyr përsëri për dëshirat" : "Hyr për dëshirat"}
                    </Link>
                  </div>
                </>
              )}
            </aside>
          </div>
        )}
      </section>
      {removedItem && (
        <div className="cart-undo" role="status">
          <span>“{removedItem.product.name}” u hoq.</span>
          <button type="button" onClick={() => void undoRemove()}>Zhbëj</button>
        </div>
      )}
    </main>
  );
}
