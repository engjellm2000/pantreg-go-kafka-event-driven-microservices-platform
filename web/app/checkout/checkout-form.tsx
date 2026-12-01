"use client";

import Link from "next/link";
import { FormEvent, useEffect, useRef, useState } from "react";
import { getCheckoutIdempotencyKey, saveGuestOrderTracking, useCart } from "../cart-provider";
import { formatPrice } from "../format-price";
import { PriceReferenceNote } from "../product-price";
import { getDeliveryAmounts } from "../delivery";

type PaymentMethod = "cod" | "raiffeisen" | "nlb" | "raiffeisen-keste" | "teb" | "procredit";

const cardOptions: { id: PaymentMethod; title: string; text: string; badge: string }[] = [
  { id: "raiffeisen", title: "Kartë — Raiffeisen Bank Kosovo", text: "Paguaj në faqen e sigurt të bankës.", badge: "R" },
];

const deliveryOptions: { id: PaymentMethod; title: string; text: string; badge: string }[] = [
  { id: "cod", title: "Paguaj gjatë pranimit", text: "Paguaj me para kur të dorëzohet porosia.", badge: "COD" },
];

const installmentOptions: { id: PaymentMethod; title: string; text: string; badge: string }[] = [
  { id: "nlb", title: "Me këste — NLB", text: "Dërgo kërkesën për financim me këste te NLB.", badge: "NLB" },
  { id: "raiffeisen-keste", title: "Me këste — Raiffeisen Bank Kosovo", text: "Dërgo kërkesën për financim me këste te Raiffeisen.", badge: "RBKO" },
  { id: "teb", title: "Me këste — TEB", text: "Dërgo kërkesën për financim me këste te TEB.", badge: "TEB" },
  { id: "procredit", title: "Me këste — ProCredit Bank", text: "Dërgo kërkesën për financim me këste te ProCredit.", badge: "PCB" },
];

// Installment financing has no bank-approval integration yet; orders would
// expire unapproved. Offer it only when that workflow is enabled.
const installmentsEnabled = process.env.NEXT_PUBLIC_INSTALLMENTS_ENABLED === "true";

const checkoutProfileKey = "shopclass-checkout-profile";

type QuotePreview = {
  subtotalMinor: number;
  shippingMinor: number;
  discountMinor: number;
  vatMinor: number;
  totalMinor: number;
  currency: string;
  couponCode: string;
};
type CheckoutProfile = {
  name: string;
  email: string;
  phone: string;
  address: string;
  city: string;
  postalCode: string;
  note: string;
};

type SavedAddress = {
  id: string;
  label: string;
  recipient: string;
  phone: string;
  street: string;
  city: string;
  postalCode: string;
  note: string;
  isDefault: boolean;
};

function readCheckoutProfile(): CheckoutProfile | null {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(checkoutProfileKey) ?? "null");
    if (!parsed || typeof parsed !== "object") return null;
    const profile = parsed as Record<string, unknown>;
    const fields = ["name", "email", "phone", "address", "city", "postalCode", "note"] as const;
    if (!fields.every((field) => typeof profile[field] === "string")) return null;
    return Object.fromEntries(fields.map((field) => [field, profile[field]])) as unknown as CheckoutProfile;
  } catch {
    return null;
  }
}

export default function CheckoutForm() {
  const { items, revision: cartRevision, subtotal, hasMixedCurrencies, ready, removePurchasedItems } = useCart();
  const [payment, setPayment] = useState<PaymentMethod>("cod");
  const [placed, setPlaced] = useState(false);
  const [fraudReviewPending, setFraudReviewPending] = useState(false);
  const [confirmationNumber, setConfirmationNumber] = useState("");
  const [placedPayment, setPlacedPayment] = useState<PaymentMethod>("cod");
  const [error, setError] = useState("");
  const [cartUpdateWarning, setCartUpdateWarning] = useState("");
  const [busy, setBusy] = useState(false);
  const [raiffeisenAvailable, setRaiffeisenAvailable] = useState(false);
  const [rememberDetails, setRememberDetails] = useState(true);
  const [signedIn, setSignedIn] = useState(false);
  const [savedAddresses, setSavedAddresses] = useState<SavedAddress[]>([]);
  const [selectedAddressId, setSelectedAddressId] = useState("");
  const formRef = useRef<HTMLFormElement>(null);
  const idempotencyKey = useRef<{ fingerprint: string; key: string } | null>(null);
  const submitInFlight = useRef(false);
  const currency = items[0]?.product.currency ?? "EUR";
  const subtotalAmount = subtotal ?? 0;
  const { feeMinor: shipping } = items.length
    ? getDeliveryAmounts(subtotalAmount)
    : { feeMinor: 0 };
  const [couponInput, setCouponInput] = useState("");
  const [couponCode, setCouponCode] = useState("");
  const [preview, setPreview] = useState<QuotePreview | null>(null);
  const [previewError, setPreviewError] = useState("");
  const total = preview ? preview.totalMinor : subtotalAmount + shipping;

  // Authoritative totals (per-seller shipping, coupon, VAT) from the pricing
  // service; the local estimate is shown only until the preview arrives.
  useEffect(() => {
    if (!ready || !items.length || hasMixedCurrencies) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      fetch("/api/quote", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          currency,
          couponCode,
          lines: items.map(({ product, quantity }) => ({ productId: product.id, quantity })),
        }),
        signal: controller.signal,
      })
        .then(async (response) => {
          const body = await response.json();
          if (!response.ok) {
            setPreview(null);
            setPreviewError(body.error ?? "");
            return;
          }
          setPreview(body as QuotePreview);
          setPreviewError("");
        })
        .catch(() => {});
    }, 300);
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [ready, items, currency, couponCode, hasMixedCurrencies]);

  useEffect(() => {
    const profile = readCheckoutProfile();
    const form = formRef.current;
    if (profile && form) {
      for (const [name, value] of Object.entries(profile)) {
        const control = form.elements.namedItem(name);
        if (control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement) {
          control.value = value;
        }
      }
    }
    if (!ready) return;
    let active = true;
    async function loadSavedDetails() {
      try {
        const profileResponse = await fetch("/api/auth/profile", { cache: "no-store" });
        if (!profileResponse.ok) return;
        const customer = await profileResponse.json() as { displayName: string; email: string; phone: string };
        if (!active) return;
        setSignedIn(true);
        const currentForm = formRef.current;
        if (currentForm) {
          for (const [name, value] of Object.entries({ name: customer.displayName, email: customer.email, phone: customer.phone })) {
            const control = currentForm.elements.namedItem(name);
            if (control instanceof HTMLInputElement) control.value = value;
          }
        }
        const addressResponse = await fetch("/api/auth/addresses", { cache: "no-store" });
        if (!addressResponse.ok) return;
        const addresses = await addressResponse.json() as SavedAddress[];
        if (!active) return;
        setSavedAddresses(addresses);
        const defaultAddress = addresses.find((address) => address.isDefault) ?? addresses[0];
        if (defaultAddress) applySavedAddress(defaultAddress);
      } catch {
        // Guests can still check out with their own details.
      }
    }
    void loadSavedDetails();
    return () => { active = false; };
  }, [ready]);

  function applySavedAddress(address: SavedAddress) {
    const form = formRef.current;
    if (!form) return;
    setSelectedAddressId(address.id);
    for (const [name, value] of Object.entries({
      name: address.recipient,
      phone: address.phone,
      address: address.street,
      city: address.city,
      postalCode: address.postalCode,
      note: address.note,
    })) {
      const control = form.elements.namedItem(name);
      if (control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement) control.value = value;
    }
  }

  useEffect(() => {
    let active = true;
    fetch("/api/payments/providers", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) return;
        const providers: unknown = await response.json();
        if (active && providers && typeof providers === "object" && "raiffeisen" in providers) {
          setRaiffeisenAvailable(providers.raiffeisen === true);
        }
      })
      .catch(() => {
        if (active) setRaiffeisenAvailable(false);
      });
    return () => { active = false; };
  }, []);

  async function waitForReservedOrder(checkoutId: string, guestCheckoutKey: string) {
    const deadline = Date.now() + 90_000;
    while (Date.now() < deadline) {
      const response = await fetch("/api/orders", {
        headers: { "idempotency-key": guestCheckoutKey },
        cache: "no-store",
      });
      if (!response.ok) throw new Error("Nuk mundëm të verifikojmë statusin e porosisë. Provo përsëri.");
      const orders: unknown = await response.json();
      const order = Array.isArray(orders)
        ? orders.find((item): item is { id: string; checkoutId?: string; status: string } =>
          !!item && typeof item === "object" && "id" in item && typeof item.id === "string" &&
          "status" in item && typeof item.status === "string" && "checkoutId" in item && item.checkoutId === checkoutId)
        : undefined;
      if (order?.status === "PENDING_PAYMENT" || order?.status === "PENDING_FRAUD_REVIEW") return order;
      if (order?.status === "FAILED" || order?.status === "CANCELLED") {
        throw new Error("Porosia nuk mund të rezervohej. Kontrollo disponueshmërinë dhe provo sërish.");
      }
      await new Promise((resolve) => window.setTimeout(resolve, 1_000));
    }
    throw new Error(`Porosia mund të jetë regjistruar, por konfirmimi po vonohet. Referenca: ${checkoutId}. Ruaje këtë numër dhe kontakto mbështetjen para se të provosh përsëri.`);
  }

  async function createRaiffeisenSession(orderId: string, guestCheckoutKey: string) {
    const deadline = Date.now() + 30_000;
    while (Date.now() < deadline) {
      const response = await fetch("/api/payments/raiffeisen-session", {
        method: "POST",
        headers: { "content-type": "application/json", "idempotency-key": guestCheckoutKey },
        body: JSON.stringify({ orderId }),
      });
      const session: { redirectUrl?: string; error?: string } = await response.json();
      if (response.ok && session.redirectUrl) return session.redirectUrl;
      if (response.status !== 404) {
        throw new Error(session.error ?? "Nuk mundëm të hapim faqen e sigurt të pagesës.");
      }
      await new Promise((resolve) => window.setTimeout(resolve, 1_000));
    }
    throw new Error(`Pagesa nuk është ende gati. Ruaje referencën e porosisë: ${orderId}.`);
  }

  function isInstallment(method: PaymentMethod) {
    return ["nlb", "raiffeisen-keste", "teb", "procredit"].includes(method);
  }

  function checkoutPaymentMethod(method: PaymentMethod) {
    if (method === "raiffeisen") return "RAIFFEISEN";
    if (method === "nlb") return "INSTALLMENT_NLB";
    if (method === "raiffeisen-keste") return "INSTALLMENT_RAIFFEISEN";
    if (method === "teb") return "INSTALLMENT_TEB";
    if (method === "procredit") return "INSTALLMENT_PROCREDIT";
    return "COD";
  }

  async function removeCheckedOutItems() {
    try {
      await removePurchasedItems(items);
    } catch {
      setCartUpdateWarning("Porosia u regjistrua, por shporta nuk u përditësua. Kontrollo porositë para se të provosh sërish.");
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitInFlight.current) return;
    if (!items.length) { setError("Shporta jote është bosh. Shto një produkt para se të vazhdosh."); return; }
    if (payment === "raiffeisen" && !raiffeisenAvailable) {
      setError("Pagesa me Raiffeisen nuk është e disponueshme tani. Zgjidh pagesën në dorë gjatë dorëzimit.");
      return;
    }
    setError("");
    setCartUpdateWarning("");
    submitInFlight.current = true;
    setBusy(true);
    const form = new FormData(event.currentTarget);
    try {
      const payload = {
        currency,
        paymentMethod: checkoutPaymentMethod(payment),
        couponCode,
        lines: items.map(({ product, quantity }) => ({ productId: product.id, quantity })),
        contact: {
          name: form.get("name"),
          email: form.get("email"),
          phone: form.get("phone"),
        },
        delivery: {
          address: form.get("address"),
          city: form.get("city"),
          postalCode: form.get("postalCode") || "",
          note: form.get("note") || "",
        },
      };
      const requestBody = JSON.stringify(payload);
      const fingerprintDigest = await crypto.subtle.digest(
        "SHA-256",
        new TextEncoder().encode(JSON.stringify({ cartRevision, payload })),
      );
      const fingerprint = Array.from(
        new Uint8Array(fingerprintDigest),
        (byte) => byte.toString(16).padStart(2, "0"),
      ).join("");
      const key = idempotencyKey.current?.fingerprint === fingerprint
        ? idempotencyKey.current.key
        : await getCheckoutIdempotencyKey(fingerprint);
      idempotencyKey.current = { fingerprint, key };
      const controller = new AbortController();
      const timeout = window.setTimeout(() => controller.abort(), 20_000);
      let response: Response;
      try {
        response = await fetch("/api/checkout", {
          method: "POST",
          headers: {
            "content-type": "application/json",
            "idempotency-key": key,
          },
          body: requestBody,
          signal: controller.signal,
        });
      } finally {
        window.clearTimeout(timeout);
      }
      const result: { id?: string; error?: string } = await response.json();
      if (!response.ok || !result.id) {
        setError(result.error ?? "Nuk mundëm ta regjistrojmë porosinë. Provo përsëri.");
        return;
      }
      if (rememberDetails && !signedIn) {
        try {
          const profile: CheckoutProfile = {
            name: String(form.get("name") ?? ""),
            email: String(form.get("email") ?? ""),
            phone: String(form.get("phone") ?? ""),
            address: String(form.get("address") ?? ""),
            city: String(form.get("city") ?? ""),
            postalCode: String(form.get("postalCode") ?? ""),
            note: String(form.get("note") ?? ""),
          };
          window.localStorage.setItem(checkoutProfileKey, JSON.stringify(profile));
        } catch {
          // Checkout remains successful when browser storage is unavailable.
        }
      } else if (!signedIn) {
        try {
          window.localStorage.removeItem(checkoutProfileKey);
        } catch {
          // The profile is only stored locally.
        }
      }
      saveGuestOrderTracking(result.id, key);
      if (payment === "raiffeisen") {
        const order = await waitForReservedOrder(result.id, key);
        if (order.status === "PENDING_FRAUD_REVIEW") {
          await removeCheckedOutItems();
          setPlacedPayment(payment);
          setConfirmationNumber(result.id);
          setFraudReviewPending(true);
          setPlaced(true);
          return;
        }
        const redirectUrl = await createRaiffeisenSession(order.id, key);
        await removeCheckedOutItems();
        window.location.assign(redirectUrl);
        return;
      }
      await removeCheckedOutItems();
      setPlacedPayment(payment);
      setConfirmationNumber(result.id);
      setPlaced(true);
    } catch (caught) {
      if (caught instanceof DOMException && caught.name === "AbortError") {
        setError("Kërkesa i kaloi afatin. Porosia mund të jetë regjistruar—kontakto mbështetjen para se ta dërgosh përsëri.");
      } else {
        setError(caught instanceof Error ? caught.message : "Nuk mundëm të përgatisim pagesën. Provo përsëri ose kontakto mbështetjen.");
      }
    } finally {
      submitInFlight.current = false;
      setBusy(false);
    }
  }

  if (!ready) return <p className="cart-loading">Po ngarkojmë përmbledhjen e porosisë…</p>;
  if (hasMixedCurrencies) return (
    <div className="empty-cart">
      <h2>Monedhat e shportës nuk përputhen</h2>
      <p>Porosia duhet të përdorë një monedhë të vetme. Hiq produktet në monedhë tjetër për të vazhduar.</p>
      <Link className="button" href="/cart">Kthehu te shporta</Link>
    </div>
  );
  if (placed) return (
    <div className="order-confirmation" role="status">
      <span className="confirmation-icon" aria-hidden="true">✓</span>
      <h2>Faleminderit për besimin!</h2>
      <p className="confirmation-state">{fraudReviewPending ? "Porosia po verifikohet" : isInstallment(placedPayment) ? "Kërkesa për financim u regjistrua" : "Kërkesa për porosi u pranua"}</p>
      <p>{fraudReviewPending
        ? "Porosia është në pritje të një verifikimi shtesë. Nuk do të kërkohet pagesë derisa verifikimi të përfundojë."
        : isInstallment(placedPayment)
        ? "Porosia është në pritje të aprovimit të financimit nga banka e zgjedhur. Ekipi do të lidhet me ty për hapat e ardhshëm."
        : "Porosia po përgatitet. Referenca e porosisë shfaqet më poshtë."}</p>
      {cartUpdateWarning && <p className="currency-warning" role="alert">{cartUpdateWarning}</p>}
      <div className="confirmation-code">Referenca e porosisë: <strong>{confirmationNumber}</strong></div>
      <Link className="button" href={`/orders/track?reference=${encodeURIComponent(confirmationNumber)}`}>Gjurmë porosinë</Link>
      <Link className="back-link" href="/">Kthehu në dyqan</Link>
    </div>
  );

  return (
    <form ref={formRef} className="checkout-layout" onSubmit={submit} aria-busy={busy}>
      <div className="checkout-fields">
        <fieldset disabled={busy}>
          <legend>Informacioni i kontaktit</legend>
          <div className="field-grid two"><label>Emri dhe mbiemri<input required name="name" autoComplete="name" placeholder="p.sh. Arta Krasniqi" /></label><label>Email<input required type="email" name="email" autoComplete="email" placeholder="arta@email.com" /></label></div>
          <label>Numri i telefonit<input required type="tel" name="phone" autoComplete="tel" placeholder="+383 44 000 000" /></label>
          <label className="check-line"><input type="checkbox" defaultChecked /> Më dërgo njoftime për statusin e porosisë me email</label>
        </fieldset>
        <fieldset disabled={busy}>
          <legend>Adresa e dërgesës</legend>
          {savedAddresses.length > 0 && <label>Adresa e ruajtur
            <select value={selectedAddressId} onChange={(event) => {
              const address = savedAddresses.find((saved) => saved.id === event.currentTarget.value);
              if (address) applySavedAddress(address);
              else {
                setSelectedAddressId("");
                const form = formRef.current;
                if (form) {
                  for (const name of ["address", "city", "postalCode", "note"]) {
                    const control = form.elements.namedItem(name);
                    if (control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement) control.value = "";
                  }
                }
              }
            }}>
              <option value="">Plotëso një adresë tjetër</option>
              {savedAddresses.map((address) => <option key={address.id} value={address.id}>{address.label}{address.isDefault ? " · E parazgjedhur" : ""} — {address.city}</option>)}
            </select>
          </label>}
          <label>Adresa<input required name="address" autoComplete="street-address" placeholder="Rruga, numri i banesës / shtëpisë" /></label>
          <div className="field-grid two"><label>Qyteti<input required name="city" autoComplete="address-level2" placeholder="Prishtinë" /></label><label>Kodi postar<input name="postalCode" autoComplete="postal-code" placeholder="10000" /></label></div>
          <label>Udhëzim për korrierin <span>(opsionale)</span><textarea name="note" placeholder="p.sh. Më telefono para dorëzimit" rows={3} /></label>
          {!signedIn && <label className="check-line">
            <input type="checkbox" checked={rememberDetails} onChange={(event) => {
              const checked = event.currentTarget.checked;
              setRememberDetails(checked);
              if (!checked) {
                try {
                  window.localStorage.removeItem(checkoutProfileKey);
                } catch {
                  // The profile is only stored locally.
                }
              }
            }} />
            Kujto të dhënat e kontaktit dhe dërgesës në këtë pajisje
          </label>}
          {signedIn && <Link className="verify-link" href="/account#adresat">Menaxho adresat e ruajtura</Link>}
        </fieldset>
        <fieldset disabled={busy}>
          <legend>Metoda e pagesës</legend>
          <div className="payment-method-group">
            <h3>Paguaj online me kartelë</h3>
            <div className="payment-options">{cardOptions.map((option) => {
              const disabled = !raiffeisenAvailable;
              const title = disabled ? `${option.title} (së shpejti)` : option.title;
              const text = disabled
                ? "Pagesa me kartë do të aktivizohet pas konfirmimit tregtar me bankën."
                : option.text;
              return <label className={`payment-option ${payment === option.id ? "selected" : ""} ${disabled ? "disabled" : ""}`} key={option.id}>
                <input type="radio" name="payment" value={option.id} checked={payment === option.id} disabled={disabled}
                  onChange={() => { setPayment(option.id); idempotencyKey.current = null; }} />
                <span className="payment-badge">{option.badge}</span>
                <span><strong>{title}</strong><small>{text}</small></span>
              </label>;
            })}</div>
          </div>
          <div className="payment-method-group">
            <h3>Paguaj gjatë pranimit</h3>
            <div className="payment-options">{deliveryOptions.map((option) => <label className={`payment-option ${payment === option.id ? "selected" : ""}`} key={option.id}>
              <input type="radio" name="payment" value={option.id} checked={payment === option.id}
                onChange={() => { setPayment(option.id); idempotencyKey.current = null; }} />
              <span className="payment-badge">{option.badge}</span>
              <span><strong>{option.title}</strong><small>{option.text}</small></span>
            </label>)}</div>
          </div>
          {installmentsEnabled && <div className="payment-method-group">
            <h3>Paguaj me këste</h3>
            <div className="payment-options">{installmentOptions.map((option) => <label className={`payment-option ${payment === option.id ? "selected" : ""}`} key={option.id}>
              <input type="radio" name="payment" value={option.id} checked={payment === option.id}
                onChange={() => { setPayment(option.id); idempotencyKey.current = null; }} />
              <span className="payment-badge">{option.badge}</span>
              <span><strong>{option.title}</strong><small>{option.text}</small></span>
            </label>)}</div>
          </div>}
          {payment === "raiffeisen" && <p className="provider-note">Pagesa kryhet në faqen e sigurt të bankës. ShopClass nuk mbledh të dhënat e kartelës.</p>}
          {isInstallment(payment) && <p className="provider-note">Kërkesa e financimit nuk është miratim i bankës. Miratimi përfundimtar dhe kushtet e kësteve konfirmohen nga banka.</p>}
        </fieldset>
      </div>
      <aside className="checkout-summary" aria-labelledby="order-summary-title">
        <h2 id="order-summary-title">Porosia jote</h2>
        {items.length ? <div className="checkout-lines">{items.map(({ product, quantity }) => <div key={product.id}><span><b>{quantity}×</b> {product.name}<small>{product.merchantName}</small><PriceReferenceNote product={product} /></span><strong>{formatPrice(product.priceMinor * quantity, product.currency)}</strong></div>)}</div> : <p>Shporta jote është bosh.</p>}
        {items.length > 0 && <div className="coupon-field">
          <label htmlFor="coupon-code">Kodi i kuponit</label>
          <div>
            <input id="coupon-code" value={couponInput} maxLength={40} autoComplete="off"
              onChange={(event) => setCouponInput(event.currentTarget.value.toUpperCase())} />
            <button className="outline-button" type="button" onClick={() => { setCouponCode(couponInput.trim()); idempotencyKey.current = null; }}>Apliko</button>
            {couponCode && <button className="text-button" type="button" onClick={() => { setCouponInput(""); setCouponCode(""); idempotencyKey.current = null; }}>Hiq</button>}
          </div>
          {couponCode && previewError && <small role="alert">{previewError}</small>}
        </div>}
        <div className="total-lines">
          <span>Nëntotali <b>{formatPrice(preview?.subtotalMinor ?? subtotalAmount, currency)}</b></span>
          {items.length > 0 && (
            <span>Dërgesa <b>{(preview ? preview.shippingMinor : shipping) ? formatPrice(preview ? preview.shippingMinor : shipping, currency) : "Falas"}</b></span>
          )}
          {preview && preview.discountMinor > 0 && <span>Zbritja ({preview.couponCode}) <b>−{formatPrice(preview.discountMinor, currency)}</b></span>}
          <strong>Gjithsej <b>{formatPrice(items.length ? total : 0, currency)}</b></strong>
          {preview && <small>Përfshirë TVSH: {formatPrice(preview.vatMinor, currency)}</small>}
        </div>
        {error && <p className="form-error" role="alert">{error}</p>}
        {busy && (
          <p className="checkout-submission-status" role="status">
            Mos mbyll ose rifresko faqen derisa të përfundojë regjistrimi i porosisë.
          </p>
        )}
        <button className="button place-order" type="submit" disabled={busy || items.length === 0}>{busy ? (payment === "raiffeisen" ? "Po përgatisim pagesën…" : isInstallment(payment) ? "Po regjistrojmë kërkesën…" : "Po regjistrojmë porosinë…") : (payment === "raiffeisen" ? "Vazhdo te Raiffeisen" : isInstallment(payment) ? "Dërgo kërkesën për këste" : "Konfirmo porosinë")} <span aria-hidden="true">→</span></button>
        <p className="terms-copy">Duke vazhduar, pranon Kushtet e përdorimit dhe Politikën e privatësisë.</p>
        <Link className="back-link" href="/cart">← Kthehu te shporta</Link>
      </aside>
    </form>
  );
}
