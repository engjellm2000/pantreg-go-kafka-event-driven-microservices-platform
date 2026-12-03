"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { AlertCircle, Banknote, BadgeCheck, ChevronLeft, Heart, Info, Lock, Minus, Plus, RotateCcw, ShieldCheck, ShoppingCart, Store, Trash2 } from "@/components/icons";
import { Button, ButtonLink } from "@/components/ui/button";
import { Alert, EmptyState, Skeleton } from "@/components/ui/primitives";
import { useCart, type StoreProduct } from "../cart-provider";
import CheckoutSteps from "../checkout-steps";
import { formatPrice } from "../format-price";
import ProductArtwork from "../product-artwork";
import { getDeliveryAmounts } from "../delivery";
import { useFavorites } from "../favorites-provider";
import { PriceReferenceNote } from "../product-price";

export default function CartPage() {
  const { items, subtotal, hasMixedCurrencies, ready, storageAvailable, adjustQuantity, removeItem, restoreItem } = useCart();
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

  return (
    <main className="container-page pb-6 pt-4 sm:pt-6">
      <CheckoutSteps current={1} />
      <h1 id="cart-title" className="mb-5 mt-5 text-2xl font-bold tracking-tight text-ink sm:text-[28px]">
        Shporta {ready && items.length > 0 && <span className="text-[17px] font-medium text-muted">({itemCount} {itemCount === 1 ? "artikull" : "artikuj"})</span>}
      </h1>

      <div className="space-y-3">
        {!storageAvailable && (
          <Alert tone="warning" role="status">
            <Info aria-hidden="true" />
            Shporta nuk mund të ruhet në këtë shfletues. Artikujt mbeten të dukshëm derisa ta mbyllësh faqen.
          </Alert>
        )}
        {mutationError && <Alert tone="danger" role="alert"><AlertCircle aria-hidden="true" />{mutationError}</Alert>}
        {removedItem && (
          <Alert tone="info" role="status" className="items-center justify-between">
            <span>“{removedItem.product.name}” u hoq nga shporta.</span>
            <Button variant="link" size="sm" onClick={() => void undoRemove()}>Zhbëj</Button>
          </Alert>
        )}
      </div>

      {!ready ? (
        <div className="mt-4 grid gap-6 lg:grid-cols-[minmax(0,1fr)_360px]" role="status" aria-label="Po ngarkojmë shportën">
          <Skeleton className="h-64 w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      ) : items.length === 0 ? (
        <div className="mt-4 rounded-lg border border-line bg-surface">
          <EmptyState
            icon={<ShoppingCart aria-hidden="true" />}
            title="Shporta jote është bosh"
            description="Zbulo produktet e ShopClass dhe të dyqaneve partnere, pastaj kthehu këtu për të porositur."
            action={<ButtonLink href="/search" variant="primary" size="lg">Shiko produktet</ButtonLink>}
          />
        </div>
      ) : (
        <div className="mt-4 grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_360px]">
          <div className="space-y-4" aria-label="Artikujt në shportë">
            {sellerGroups.map((group) => (
              <section key={group.key} className="overflow-hidden rounded-lg border border-line bg-surface" aria-label={`Dërgesa nga ${group.name}`}>
                <header className="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-canvas px-4 py-3">
                  <p className="flex items-center gap-2 text-[14px] font-semibold text-ink">
                    <Store className="size-4 text-brand-700" aria-hidden="true" />
                    Dërgesa nga {group.name}
                    <BadgeCheck className="size-4 text-brand-600" aria-label="Dyqan i verifikuar" />
                  </p>
                  <p className="text-[12.5px] text-muted">
                    {group.delivery.feeMinor === 0
                      ? <span className="font-semibold text-success-700">Dërgesë falas</span>
                      : <>Dërgesa {formatPrice(group.delivery.feeMinor, currency)}</>}
                  </p>
                </header>
                <ul className="divide-y divide-line">
                  {group.lines.map(({ product, quantity }) => (
                    <li className="flex gap-3 p-4 sm:gap-4" key={product.id}>
                      <Link href={`/products/${encodeURIComponent(product.id)}`} className="relative size-20 shrink-0 overflow-hidden rounded-md border border-line sm:size-24" tabIndex={-1} aria-hidden="true">
                        <ProductArtwork product={product} />
                      </Link>
                      <div className="flex min-w-0 flex-1 flex-col gap-1 sm:flex-row sm:gap-4">
                        <div className="min-w-0 flex-1">
                          <h2 className="text-[14.5px] font-semibold leading-snug text-ink">
                            <Link href={`/products/${encodeURIComponent(product.id)}`} className="hover:text-brand-700 hover:underline">{product.name}</Link>
                          </h2>
                          <p className="mt-0.5 text-[12.5px] text-muted">
                            {product.brandName ? `${product.brandName} · ` : ""}{formatPrice(product.priceMinor, product.currency)} / copë
                          </p>
                          <PriceReferenceNote product={product} />
                          <div className="mt-3 flex items-center gap-3">
                            <div className="inline-flex h-9 items-center rounded-md border border-line-strong" role="group" aria-label={`Sasia e ${product.name}`}>
                              <button
                                type="button"
                                className="grid h-full w-9 place-items-center text-ink-soft hover:bg-canvas disabled:opacity-40"
                                aria-label={`Zvogëlo sasinë e ${product.name}`}
                                disabled={quantity <= 1}
                                onClick={() => runCartMutation(adjustQuantity(product.id, -1))}
                              >
                                <Minus className="size-4" aria-hidden="true" />
                              </button>
                              <output className="tabular w-8 text-center text-[14px] font-semibold" aria-live="polite">{quantity}</output>
                              <button
                                type="button"
                                className="grid h-full w-9 place-items-center text-ink-soft hover:bg-canvas disabled:opacity-40"
                                aria-label={`Rrit sasinë e ${product.name}`}
                                disabled={quantity >= 99}
                                onClick={() => runCartMutation(adjustQuantity(product.id, 1))}
                              >
                                <Plus className="size-4" aria-hidden="true" />
                              </button>
                            </div>
                            <button
                              className="inline-flex items-center gap-1 text-[13px] font-medium text-muted hover:text-danger-600"
                              type="button"
                              onClick={() => void removeCartLine(product, quantity)}
                              aria-label={`Hiq ${product.name} nga shporta`}
                            >
                              <Trash2 className="size-4" aria-hidden="true" /> Hiq
                            </button>
                          </div>
                        </div>
                        <strong className="tabular text-[16px] font-bold text-ink sm:text-right">{formatPrice(product.priceMinor * quantity, product.currency)}</strong>
                      </div>
                    </li>
                  ))}
                </ul>
                {group.delivery.feeMinor > 0 && (
                  <p className="border-t border-line px-4 py-2.5 text-[12.5px] text-muted">
                    Shto edhe {formatPrice(group.delivery.remainingForFreeDeliveryMinor, currency)} nga {group.name} për dërgesë falas nga ky dyqan.
                  </p>
                )}
              </section>
            ))}
            <Link href="/search" className="inline-flex items-center gap-1 text-[14px] font-semibold text-brand-700 hover:underline">
              <ChevronLeft className="size-4" aria-hidden="true" /> Vazhdo blerjen
            </Link>
          </div>

          <aside className="space-y-3 lg:sticky lg:top-36" aria-labelledby="summary-title">
            <div className="rounded-lg border border-line bg-surface p-5 shadow-card">
              <h2 id="summary-title" className="text-lg font-bold text-ink">Përmbledhja e porosisë</h2>
              {hasMixedCurrencies ? (
                <Alert tone="danger" role="alert" className="mt-4">
                  Shporta përmban produkte në monedha të ndryshme. Hiq produktet në monedhë tjetër për të parë një total të saktë dhe për të vazhduar.
                </Alert>
              ) : (
                <>
                  <dl className="mt-4 space-y-2.5 text-[14px]">
                    <div className="flex justify-between gap-4">
                      <dt className="text-ink-soft">Nëntotali ({itemCount} {itemCount === 1 ? "artikull" : "artikuj"})</dt>
                      <dd className="tabular font-medium text-ink">{formatPrice(subtotal ?? 0, currency)}</dd>
                    </div>
                    <div className="flex justify-between gap-4">
                      <dt className="text-ink-soft">
                        Dërgesa
                        <span className="block text-[12px] text-muted">{sellerGroups.length} {sellerGroups.length === 1 ? "dyqan" : "dyqane"} · vlerësim</span>
                      </dt>
                      <dd className="tabular font-medium text-ink">{deliveryTotal === 0 ? <span className="text-success-700">Falas</span> : formatPrice(deliveryTotal, currency)}</dd>
                    </div>
                    <div className="flex items-baseline justify-between gap-4 border-t border-line pt-3">
                      <dt className="text-[15px] font-bold text-ink">Totali i vlerësuar</dt>
                      <dd className="tabular text-xl font-extrabold text-ink">{formatPrice((subtotal ?? 0) + deliveryTotal, currency)}</dd>
                    </div>
                  </dl>
                  <p className="mt-1 text-[12px] text-muted">TVSH e përfshirë. Kuponi dhe totali përfundimtar konfirmohen në hapin e pagesës.</p>
                  <ButtonLink href="/checkout" variant="cta" size="lg" block className="mt-5">
                    <Lock aria-hidden="true" /> Vazhdo te pagesa
                  </ButtonLink>
                  <Link
                    className="mt-3 flex items-center justify-center gap-1.5 text-[13.5px] font-medium text-ink-soft hover:text-brand-700"
                    href={authStatus === "authenticated"
                      ? "/account#te-ruajtura"
                      : "/login?next=%2Faccount%23te-ruajtura"}
                  >
                    <Heart className="size-4" aria-hidden="true" />
                    {authStatus === "authenticated"
                      ? "Shiko të ruajturat"
                      : authStatus === "error" ? "Hyr përsëri për të ruajturat" : "Hyr për të ruajturat"}
                  </Link>
                </>
              )}
            </div>
            <ul className="space-y-2.5 rounded-lg border border-line bg-surface p-4 text-[13px] text-ink-soft">
              <li className="flex items-center gap-2.5"><ShieldCheck className="size-4 shrink-0 text-success-600" aria-hidden="true" /> Pagesë me kartë në faqen e sigurt të Raiffeisen Bank</li>
              <li className="flex items-center gap-2.5"><Banknote className="size-4 shrink-0 text-success-600" aria-hidden="true" /> Ose paguaj me para në dorë gjatë dorëzimit</li>
              <li className="flex items-center gap-2.5"><RotateCcw className="size-4 shrink-0 text-success-600" aria-hidden="true" /> Kthimet kërkohen direkt nga porosia</li>
            </ul>
          </aside>
        </div>
      )}
    </main>
  );
}
