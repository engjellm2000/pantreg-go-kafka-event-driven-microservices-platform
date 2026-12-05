"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { AlertCircle, Banknote, BadgeCheck, ChevronLeft, Heart, Info, Lock, Minus, Plus, RotateCcw, ShieldCheck, ShoppingCart, Store, Trash2, Truck } from "@/components/icons";
import { Button, ButtonLink } from "@/components/ui/button";
import { Alert, EmptyState, Skeleton } from "@/components/ui/primitives";
import { useCart, type StoreProduct } from "../cart-provider";
import BoughtTogether from "../bought-together";
import CheckoutSteps from "../checkout-steps";
import { formatPrice } from "../format-price";
import ProductArtwork from "../product-artwork";
import { getDeliveryAmounts } from "../delivery";
import ArrivalDate from "../arrival-date";
import { useCardPayments } from "../use-card-payments";
import { slowestDeliveryDays } from "../delivery-estimate";
import { useFavorites } from "../favorites-provider";
import { PriceReferenceNote } from "../product-price";
import styles from "./page.module.css";

export default function CartPage() {
  const { items, subtotal, hasMixedCurrencies, ready, storageAvailable, adjustQuantity, removeItem, restoreItem } = useCart();
  const cardPayments = useCardPayments();
  const { authStatus } = useFavorites();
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

  const currency = items[0]?.product.currency ?? "EUR";
  // Shipping is charged per seller shipment (see services/pricing): group lines by seller.
  const sellerGroups = Array.from(
    items.reduce((groups, line) => {
      const key = line.product.merchantId ?? line.product.merchantName;
      const group = groups.get(key) ?? { key, name: line.product.merchantName, type: line.product.merchantType, lines: [] as typeof items };
      group.lines.push(line);
      groups.set(key, group);
      return groups;
    }, new Map<string, { key: string; name: string; type: StoreProduct["merchantType"]; lines: typeof items }>()).values(),
  ).map((group) => {
    const groupSubtotal = group.lines.reduce((sum, line) => sum + line.product.priceMinor * line.quantity, 0);
    return { ...group, subtotal: groupSubtotal, delivery: getDeliveryAmounts(groupSubtotal) };
  });
  const deliveryTotal = sellerGroups.reduce((sum, group) => sum + group.delivery.feeMinor, 0);
  const itemCount = items.reduce((sum, line) => sum + line.quantity, 0);
  // What the offers take off the prices before them, for the summary.
  const offerSavings = items.reduce((sum, { product, quantity }) =>
    sum + Math.max(0, (product.compareAtPriceMinor ?? 0) - product.priceMinor) * quantity, 0);

  return (
    <main className={`${styles.page} container-page`}>
      <CheckoutSteps current={1} />
      <h1 id="cart-title" className={styles.title}>
        Shporta {ready && items.length > 0 && <span className={styles.count}>({itemCount} {itemCount === 1 ? "artikull" : "artikuj"})</span>}
      </h1>

      <div className={styles.notices}>
        {!storageAvailable && (
          <Alert tone="warning" role="status">
            <Info aria-hidden="true" />
            Shporta nuk mund të ruhet në këtë shfletues. Artikujt mbeten të dukshëm derisa ta mbyllësh faqen.
          </Alert>
        )}
        {mutationError && <Alert tone="danger" role="alert"><AlertCircle aria-hidden="true" />{mutationError}</Alert>}
        {removedItem && (
          <Alert tone="info" role="status" className={styles.alertRow}>
            <span>“{removedItem.product.name}” u hoq nga shporta.</span>
            <Button variant="link" size="sm" onClick={() => void undoRemove()}>Zhbëj</Button>
          </Alert>
        )}
      </div>

      {!ready ? (
        <div className={styles.loadingLayout} role="status" aria-label="Po ngarkojmë shportën">
          <Skeleton className={styles.skeleton} />
          <Skeleton className={styles.skeleton} />
        </div>
      ) : items.length === 0 ? (
        <div className={styles.emptyBox}>
          <EmptyState
            icon={<ShoppingCart aria-hidden="true" />}
            title="Shporta jote është bosh"
            description="Zbulo produktet e Pantreg dhe të dyqaneve partnere, pastaj kthehu këtu për të porositur."
            action={<ButtonLink href="/search" variant="primary" size="lg">Shiko produktet</ButtonLink>}
          />
        </div>
      ) : (
        <div className={styles.layout}>
          <div className={styles.groups} aria-label="Artikujt në shportë">
            {sellerGroups.map((group) => (
              <section key={group.key} className={styles.sellerGroup} aria-label={`Dërgesa nga ${group.name}`}>
                <header className={styles.groupHeader}>
                  <p className={styles.groupTitle}>
                    <Store className={styles.groupIcon} aria-hidden="true" />
                    Dërgesa nga {group.name}
                    <BadgeCheck className={styles.verifiedIcon} aria-label="Dyqan i verifikuar" />
                  </p>
                  <p className={styles.groupDelivery}>
                    {group.delivery.feeMinor === 0
                      ? <span className={styles.freeDelivery}>Dërgesë falas</span>
                      : <>Dërgesa {formatPrice(group.delivery.feeMinor, currency)}</>}
                  </p>
                </header>
                <ul className={styles.lines}>
                  {group.lines.map(({ product, quantity }) => (
                    <li className={styles.line} key={product.id}>
                      <Link href={`/products/${encodeURIComponent(product.id)}`} className={styles.lineImage} tabIndex={-1} aria-hidden="true">
                        <ProductArtwork product={product} />
                      </Link>
                      <div className={styles.lineBody}>
                        <div className={styles.lineInfo}>
                          <h2 className={styles.lineName}>
                            <Link href={`/products/${encodeURIComponent(product.id)}`} className={styles.lineLink}>{product.name}</Link>
                          </h2>
                          <p className={styles.lineMeta}>
                            {product.brandName ? `${product.brandName} · ` : ""}{formatPrice(product.priceMinor, product.currency)} / copë
                          </p>
                          <PriceReferenceNote product={product} />
                          <div className={styles.lineActions}>
                            <div className={styles.stepper} role="group" aria-label={`Sasia e ${product.name}`}>
                              <button
                                type="button"
                                className={styles.stepperButton}
                                aria-label={`Zvogëlo sasinë e ${product.name}`}
                                disabled={quantity <= 1}
                                onClick={() => runCartMutation(adjustQuantity(product.id, -1))}
                              >
                                <Minus className={styles.icon} aria-hidden="true" />
                              </button>
                              <output className={styles.quantity} aria-live="polite">{quantity}</output>
                              <button
                                type="button"
                                className={styles.stepperButton}
                                aria-label={`Rrit sasinë e ${product.name}`}
                                disabled={quantity >= 99}
                                onClick={() => runCartMutation(adjustQuantity(product.id, 1))}
                              >
                                <Plus className={styles.icon} aria-hidden="true" />
                              </button>
                            </div>
                            <button
                              className={styles.remove}
                              type="button"
                              onClick={() => void removeCartLine(product, quantity)}
                              aria-label={`Hiq ${product.name} nga shporta`}
                            >
                              <Trash2 className={styles.icon} aria-hidden="true" /> Hiq
                            </button>
                          </div>
                        </div>
                        <span className={styles.lineTotals}>
                          <strong className={styles.lineTotal}>{formatPrice(product.priceMinor * quantity, product.currency)}</strong>
                          {(product.compareAtPriceMinor ?? 0) > product.priceMinor && (
                            <del className={styles.lineCompareAt}>
                              <span className="sr-only">Para ofertës </span>
                              {formatPrice((product.compareAtPriceMinor ?? 0) * quantity, product.currency)}
                            </del>
                          )}
                        </span>
                      </div>
                    </li>
                  ))}
                </ul>
                <p className={styles.arrival}>
                  <Truck className={styles.arrivalIcon} aria-hidden="true" />
                  <span>Arrin <strong><ArrivalDate days={slowestDeliveryDays(group.lines.map(({ product }) => product))} /></strong></span>
                </p>
                {group.delivery.remainingForFreeDeliveryMinor > 0 && (
                  <p className={styles.deliveryHint}>
                    Shto edhe {formatPrice(group.delivery.remainingForFreeDeliveryMinor, currency)} nga {group.name} për dërgesë falas nga ky dyqan.
                  </p>
                )}
              </section>
            ))}
            <Link href="/search" className={styles.continueLink}>
              <ChevronLeft className={styles.icon} aria-hidden="true" /> Vazhdo blerjen
            </Link>
          </div>

          <aside className={styles.summaryColumn} aria-labelledby="summary-title">
            <div className={styles.summary}>
              <h2 id="summary-title" className={styles.summaryTitle}>Përmbledhja e porosisë</h2>
              {hasMixedCurrencies ? (
                <Alert tone="danger" role="alert" className={styles.summaryAlert}>
                  Shporta përmban produkte në monedha të ndryshme. Hiq produktet në monedhë tjetër për të parë një total të saktë dhe për të vazhduar.
                </Alert>
              ) : (
                <>
                  <dl className={styles.totals}>
                    <div className={styles.totalRow}>
                      <dt className={styles.totalLabel}>Nëntotali ({itemCount} {itemCount === 1 ? "artikull" : "artikuj"})</dt>
                      <dd className={styles.totalValue}>{formatPrice(subtotal ?? 0, currency)}</dd>
                    </div>
                    <div className={styles.totalRow}>
                      <dt className={styles.totalLabel}>
                        Dërgesa
                        <span className={styles.totalNote}>{sellerGroups.length} {sellerGroups.length === 1 ? "dyqan" : "dyqane"} · vlerësim</span>
                      </dt>
                      <dd className={styles.totalValue}>{deliveryTotal === 0 ? <span className={styles.free}>Falas</span> : formatPrice(deliveryTotal, currency)}</dd>
                    </div>
                    <div className={styles.grandTotal}>
                      <dt className={styles.grandLabel}>Totali i vlerësuar</dt>
                      <dd className={styles.grandValue}>{formatPrice((subtotal ?? 0) + deliveryTotal, currency)}</dd>
                    </div>
                  </dl>
                  {offerSavings > 0 && (
                    <p className={styles.saving}>Me ofertat kursen {formatPrice(offerSavings, currency)} nga çmimet para ofertës.</p>
                  )}
                  <p className={styles.vatNote}>TVSH e përfshirë. Kuponi dhe totali përfundimtar konfirmohen në hapin e pagesës.</p>
                  <ButtonLink href="/checkout" variant="cta" size="lg" block className={styles.checkoutButton}>
                    <Lock aria-hidden="true" /> Vazhdo te pagesa
                  </ButtonLink>
                  <Link
                    className={styles.favouritesLink}
                    href={authStatus === "authenticated"
                      ? "/account#te-ruajtura"
                      : "/login?next=%2Faccount%23te-ruajtura"}
                  >
                    <Heart className={styles.icon} aria-hidden="true" />
                    {authStatus === "authenticated"
                      ? "Shiko të ruajturat"
                      : authStatus === "error" ? "Hyr përsëri për të ruajturat" : "Hyr për të ruajturat"}
                  </Link>
                </>
              )}
            </div>
            <ul className={styles.assurances}>
              {cardPayments ? <>
                <li className={styles.assurance}><ShieldCheck className={styles.assuranceIcon} aria-hidden="true" /> Pagesë me kartë në faqen e sigurt të Raiffeisen Bank</li>
                <li className={styles.assurance}><Banknote className={styles.assuranceIcon} aria-hidden="true" /> Ose paguaj me para në dorë gjatë dorëzimit</li>
              </> : (
                <li className={styles.assurance}><Banknote className={styles.assuranceIcon} aria-hidden="true" /> Paguaj me para në dorë gjatë dorëzimit</li>
              )}
              <li className={styles.assurance}><RotateCcw className={styles.assuranceIcon} aria-hidden="true" /> Kthimet kërkohen direkt nga porosia</li>
            </ul>
          </aside>
        </div>
      )}
      {ready && items.length > 0 && (
        <BoughtTogether idPrefix="cart-bought-together" productIds={items.map((line) => line.product.id)}
          title="Blerësit shtuan edhe këto" description="Produkte që porositen shpesh bashkë me ato në shportën tënde." />
      )}
    </main>
  );
}
