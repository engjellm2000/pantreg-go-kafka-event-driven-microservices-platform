"use client";

import Link from "next/link";
import { FormEvent, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { getCheckoutIdempotencyKey, saveGuestOrderTracking, useCart } from "../cart-provider";
import {
  AlertCircle, Banknote, CheckCircle2, Clock, CreditCard, Landmark, Loader2, Lock, MapPin, PackageSearch,
  RotateCcw, ShieldCheck, ShoppingCart, TicketPercent, Truck, UserRound, Wallet,
} from "@/components/icons";
import { Button, ButtonLink } from "@/components/ui/button";
import { Alert, EmptyState, Field, Input, NativeSelect, Skeleton, Textarea } from "@/components/ui/primitives";
import { cn } from "@/lib/cn";
import CheckoutSteps from "../checkout-steps";
import { formatPrice } from "../format-price";
import ProductArtwork from "../product-artwork";
import { PriceReferenceNote } from "../product-price";
import { getDeliveryAmounts } from "../delivery";
import { couponMessage } from "../coupon-messages";
import { couponSummary, usePersonalCoupons } from "../my-coupons";
import styles from "./checkout-form.module.css";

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

// A saved profile is only read, never watched: the box reflects it on load.
const subscribeToNothing = () => () => {};
const hasSavedCheckoutProfile = () => readCheckoutProfile() !== null;

export default function CheckoutForm() {
  const { items, revision: cartRevision, subtotal, hasMixedCurrencies, ready, removePurchasedItems } = useCart();
  const [payment, setPayment] = useState<PaymentMethod>("cod");
  const [placed, setPlaced] = useState(false);
  // Set once an order exists: the cart empties just before the confirmation
  // (or the bank redirect), and that moment must not read as "empty cart".
  const [orderCreated, setOrderCreated] = useState(false);
  const [fraudReviewPending, setFraudReviewPending] = useState(false);
  const [confirmationNumber, setConfirmationNumber] = useState("");
  const [placedPayment, setPlacedPayment] = useState<PaymentMethod>("cod");
  const [error, setError] = useState("");
  const [cartUpdateWarning, setCartUpdateWarning] = useState("");
  const [busy, setBusy] = useState(false);
  const [raiffeisenAvailable, setRaiffeisenAvailable] = useState(false);
  // Guests opt in to keeping their details on this device; an earlier
  // choice to keep them (a saved profile) stands until they change it.
  const savedProfile = useSyncExternalStore(subscribeToNothing, hasSavedCheckoutProfile, () => false);
  const [rememberChoice, setRememberChoice] = useState<boolean | null>(null);
  const rememberDetails = rememberChoice ?? savedProfile;
  const [signedIn, setSignedIn] = useState(false);
  // The account's own coupon (first order), offered with one tap.
  const personalCoupons = usePersonalCoupons(signedIn);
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
            setPreviewError(couponMessage(body.error) ?? body.error ?? "");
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
        // Upstream messages are English and technical. A 5xx can mean the order
        // was still being registered: retrying reuses the same idempotency key,
        // so it returns that order instead of creating a second one.
        const stillProcessing = response.status >= 500 || /in progress/i.test(result.error ?? "");
        setError(stillProcessing
          ? "Porosia nuk u konfirmua në kohë. Provo përsëri: nuk do të krijohet porosi e dyfishtë."
          : response.status === 409 || response.status === 422
            ? "Çmimi ose oferta ndryshoi ndërkohë. Rifresko faqen dhe provo përsëri."
            : couponMessage(result.error) ?? result.error ?? "Nuk mundëm ta regjistrojmë porosinë. Provo përsëri.");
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
      setOrderCreated(true);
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

  const sectionClass = styles.section;
  const sectionTitle = (step: number, title: string, icon: React.ReactNode) => (
    <legend className={styles.legend}>
      <span className={styles.stepNumber} aria-hidden="true">{step}</span>
      <span className={styles.sectionTitle}>{title}</span>
      <span className={styles.sectionIcon} aria-hidden="true">{icon}</span>
    </legend>
  );
  const paymentCard = (
    option: { id: PaymentMethod; title: string; text: string; badge: string },
    icon: React.ReactNode,
  ) => (
    <label
      key={option.id}
      className={cn(
        styles.option,
        payment === option.id ? styles.optionSelected : styles.optionIdle,
      )}
    >
      <input
        type="radio"
        name="payment"
        value={option.id}
        checked={payment === option.id}
        className={styles.radio}
        onChange={() => { setPayment(option.id); idempotencyKey.current = null; }}
      />
      <span className={styles.optionText}>
        <span className={styles.optionTitle}>{option.title}</span>
        <span className={styles.optionDescription}>{option.text}</span>
      </span>
      <span className={styles.optionIcon} aria-hidden="true">{icon}</span>
    </label>
  );

  if (!ready) {
    return (
      <>
        {/* The same steps as the loaded page, so nothing moves down when it arrives. */}
        <div className={styles.header}>
          <CheckoutSteps current={2} />
        </div>
        <div className={styles.loadingLayout} role="status" aria-label="Po ngarkojmë përmbledhjen e porosisë">
          <Skeleton className={styles.skeletonForm} />
          <Skeleton className={styles.skeletonSummary} />
        </div>
      </>
    );
  }
  if (hasMixedCurrencies) return (
    <div className={styles.emptyBox}>
      <EmptyState
        icon={<AlertCircle aria-hidden="true" />}
        title="Monedhat e shportës nuk përputhen"
        description="Porosia duhet të përdorë një monedhë të vetme. Hiq produktet në monedhë tjetër për të vazhduar."
        action={<ButtonLink href="/cart" variant="primary">Kthehu te shporta</ButtonLink>}
      />
    </div>
  );
  if (!items.length && !placed && !orderCreated) return (
    <>
      <div className={styles.header}>
        <CheckoutSteps current={2} />
      </div>
      <div className={styles.emptyBox}>
        <EmptyState
          icon={<ShoppingCart aria-hidden="true" />}
          title="Shporta jote është bosh"
          description="Shto produkte në shportë, pastaj kthehu këtu për të përfunduar porosinë."
          action={<ButtonLink href="/search" variant="primary" size="lg">Shiko produktet</ButtonLink>}
        />
      </div>
    </>
  );
  if (placed) return (
    <div className={styles.confirmation}>
      <CheckoutSteps current={3} />
      <div className={styles.confirmationCard} role="status">
        <span className={cn(styles.statusIcon, fraudReviewPending ? styles.statusPending : styles.statusDone)} aria-hidden="true">
          {fraudReviewPending ? <Clock className={styles.statusSvg} /> : <CheckCircle2 className={styles.statusSvg} />}
        </span>
        <h2 className={styles.confirmationTitle}>Faleminderit për porosinë!</h2>
        <p className={styles.confirmationStatus}>
          {fraudReviewPending ? "Porosia po verifikohet" : isInstallment(placedPayment) ? "Kërkesa për financim u regjistrua" : "Kërkesa për porosi u pranua"}
        </p>
        <p className={styles.confirmationText}>
          {fraudReviewPending
            ? "Porosia është në pritje të një verifikimi shtesë. Nuk do të kërkohet pagesë derisa verifikimi të përfundojë."
            : isInstallment(placedPayment)
              ? "Porosia është në pritje të aprovimit të financimit nga banka e zgjedhur. Ekipi do të lidhet me ty për hapat e ardhshëm."
              : "Porosia po përgatitet. Do të marrësh njoftime me email për çdo ndryshim të statusit."}
        </p>
        {cartUpdateWarning && <Alert tone="warning" role="alert" className={styles.confirmationAlert}>{cartUpdateWarning}</Alert>}
        <div className={styles.reference}>
          <p className={styles.referenceLabel}>Referenca e porosisë</p>
          <p className={styles.referenceValue}>{confirmationNumber}</p>
        </div>
        <div className={styles.confirmationActions}>
          <ButtonLink href={`/orders/track?reference=${encodeURIComponent(confirmationNumber)}`} variant="primary" size="lg">
            <PackageSearch aria-hidden="true" /> Gjurmo porosinë
          </ButtonLink>
          <ButtonLink href="/" variant="secondary" size="lg">Vazhdo blerjen</ButtonLink>
        </div>
        {placedPayment === "cod" && !fraudReviewPending && (
          <p className={styles.cashNote}>
            <Banknote className={styles.icon} aria-hidden="true" /> Përgatit pagesën me para në dorë për korrierin.
          </p>
        )}
      </div>
    </div>
  );

  return (
    <>
      <div className={styles.header}>
        <CheckoutSteps current={2} />
        <div className={styles.headerRow}>
          <div>
            <h1 id="checkout-title" className={styles.title}>Përfundo porosinë</h1>
            <p className={styles.subtitle}>
              {signedIn ? "Je i kyçur; të dhënat u plotësuan nga llogaria jote." : "Porosit si mysafir, llogaria nuk kërkohet."}{" "}
              {!signedIn && <Link href="/login?next=%2Fcheckout" className={styles.signInLink}>Hyr në llogari</Link>}
            </p>
          </div>
          <p className={styles.secure}>
            <Lock className={styles.icon} aria-hidden="true" /> Lidhje e sigurt
          </p>
        </div>
      </div>
      <form ref={formRef} className={styles.layout} onSubmit={submit} aria-busy={busy} aria-labelledby="checkout-title">
        <div className={styles.sections}>
          <fieldset disabled={busy} className={sectionClass}>
            {sectionTitle(1, "Të dhënat e kontaktit", <UserRound />)}
            <div className={styles.fieldGrid}>
              <Field label="Emri dhe mbiemri" htmlFor="checkout-name">
                <Input id="checkout-name" required name="name" autoComplete="name" placeholder="Arta Krasniqi" />
              </Field>
              <Field label="Email" htmlFor="checkout-email" hint="Konfirmimi dhe njoftimet dërgohen këtu.">
                <Input id="checkout-email" required type="email" name="email" autoComplete="email" placeholder="arta@email.com" />
              </Field>
              <Field label="Numri i telefonit" htmlFor="checkout-phone" hint="Korrieri të telefonon para dorëzimit." className={styles.fullWidth}>
                <Input id="checkout-phone" required type="tel" name="phone" autoComplete="tel" placeholder="+383 44 000 000" />
              </Field>
            </div>
            <label className={styles.checkRow}>
              <input type="checkbox" defaultChecked className={styles.checkbox} /> Më dërgo njoftime për statusin e porosisë me email
            </label>
          </fieldset>

          <fieldset disabled={busy} className={sectionClass}>
            {sectionTitle(2, "Adresa e dërgesës", <MapPin />)}
            <div className={styles.fieldGrid}>
              {savedAddresses.length > 0 && (
                <Field label="Adresa e ruajtur" htmlFor="checkout-saved-address" className={styles.fullWidth}>
                  <NativeSelect id="checkout-saved-address" value={selectedAddressId} onChange={(event) => {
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
                  </NativeSelect>
                </Field>
              )}
              <Field label="Adresa" htmlFor="checkout-address" className={styles.fullWidth}>
                <Input id="checkout-address" required name="address" autoComplete="street-address" placeholder="Rruga, numri i banesës / shtëpisë" />
              </Field>
              <Field label="Qyteti" htmlFor="checkout-city">
                <Input id="checkout-city" required name="city" autoComplete="address-level2" placeholder="Prishtinë" />
              </Field>
              <Field label="Kodi postar" htmlFor="checkout-postal" optional>
                <Input id="checkout-postal" name="postalCode" autoComplete="postal-code" placeholder="10000" />
              </Field>
              <Field label="Udhëzim për korrierin" htmlFor="checkout-note" optional className={styles.fullWidth}>
                <Textarea id="checkout-note" name="note" placeholder="Më telefono para dorëzimit" rows={2} />
              </Field>
            </div>
            {!signedIn && (
              <label className={styles.checkRow}>
                <input type="checkbox" className={styles.checkbox} checked={rememberDetails} onChange={(event) => {
                  const checked = event.currentTarget.checked;
                  setRememberChoice(checked);
                  if (!checked) {
                    try {
                      window.localStorage.removeItem(checkoutProfileKey);
                    } catch {
                      // The profile is only stored locally.
                    }
                  }
                }} />
                Kujto të dhënat e kontaktit dhe dërgesës në këtë pajisje
              </label>
            )}
            {signedIn && <Link className={styles.addressLink} href="/account#adresat">Menaxho adresat e ruajtura</Link>}
          </fieldset>

          <fieldset disabled={busy} className={sectionClass}>
            {sectionTitle(3, "Mënyra e pagesës", <Wallet />)}
            <div className={styles.options} role="radiogroup" aria-label="Mënyra e pagesës">
              {deliveryOptions.map((option) => paymentCard(option, <Banknote />))}
              {/* Card payment is offered only while it is live; a greyed-out
                  "coming soon" option only invites "why not?". */}
              {raiffeisenAvailable && cardOptions.map((option) => paymentCard(option, <CreditCard />))}
              {installmentsEnabled && (
                <div className={styles.installments}>
                  <p className={styles.installmentsLabel}>Paguaj me këste</p>
                  {installmentOptions.map((option) => paymentCard(option, <Landmark />))}
                </div>
              )}
            </div>
            {payment === "raiffeisen" && (
              <Alert tone="info" className={styles.paymentAlert}><ShieldCheck aria-hidden="true" />Pagesa kryhet në faqen e sigurt të bankës. Pantreg nuk mbledh të dhënat e kartelës.</Alert>
            )}
            {payment === "cod" && (
              <p className={styles.cashText}>Paguan me para në dorë korrierit kur merr çdo paketë.</p>
            )}
            {isInstallment(payment) && (
              <Alert tone="warning" className={styles.paymentAlert}>Kërkesa e financimit nuk është miratim i bankës. Miratimi përfundimtar dhe kushtet e kësteve konfirmohen nga banka.</Alert>
            )}
          </fieldset>
        </div>

        <aside className={styles.summaryColumn} aria-labelledby="order-summary-title">
          <div className={styles.summary}>
            <div className={styles.summaryHeader}>
              <h2 id="order-summary-title" className={styles.sectionTitle}>Porosia jote</h2>
              <Link href="/cart" className={styles.editLink}>Ndrysho</Link>
            </div>
            {items.length ? (
              <ul className={styles.items}>
                {items.map(({ product, quantity }) => (
                  <li key={product.id} className={styles.item}>
                    <span className={styles.itemImage}>
                      <ProductArtwork product={product} />
                      <span className={styles.itemQuantity}>{quantity}</span>
                    </span>
                    <span className={styles.optionText}>
                      <span className={styles.itemName}>{product.name}</span>
                      <span className={styles.itemMeta}>{quantity} × {formatPrice(product.priceMinor, product.currency)} · {product.merchantName}</span>
                      <PriceReferenceNote product={product} />
                    </span>
                    <strong className={styles.itemTotal}>{formatPrice(product.priceMinor * quantity, product.currency)}</strong>
                  </li>
                ))}
              </ul>
            ) : <p className={styles.emptyCart}>Shporta jote është bosh.</p>}

            {items.length > 0 && (
              <div className={styles.summarySection}>
                <label htmlFor="coupon-code" className={styles.couponLabel}>
                  <TicketPercent className={styles.icon} aria-hidden="true" /> Kodi i kuponit
                </label>
                <div className={styles.couponRow}>
                  <Input id="coupon-code" className={styles.couponInput} value={couponInput} maxLength={40} autoComplete="off"
                    placeholder="KODI"
                    onChange={(event) => setCouponInput(event.currentTarget.value.toUpperCase())} />
                  <Button variant="secondary" onClick={() => { setCouponCode(couponInput.trim()); idempotencyKey.current = null; }}>Apliko</Button>
                </div>
                {!couponCode && personalCoupons.map((coupon) => (
                  <p key={coupon.code} className={styles.couponSuggestion}>
                    <span>Ke {couponSummary(coupon)}.</span>
                    <button type="button" className={styles.couponSuggestionApply}
                      onClick={() => { setCouponInput(coupon.code); setCouponCode(coupon.code); idempotencyKey.current = null; }}>
                      Apliko {coupon.code}
                    </button>
                  </p>
                ))}
                {couponCode && !previewError && preview?.couponCode && (
                  <p className={styles.couponApplied}>
                    <span className={styles.couponName}><CheckCircle2 className={styles.smallIcon} aria-hidden="true" /> Kuponi {preview.couponCode} u aplikua</span>
                    <button className={styles.couponRemove} type="button" onClick={() => { setCouponInput(""); setCouponCode(""); idempotencyKey.current = null; }}>Hiq</button>
                  </p>
                )}
                {couponCode && previewError && (
                  <p className={styles.couponError} role="alert">
                    {previewError}
                    <button className={styles.couponErrorRemove} type="button" onClick={() => { setCouponInput(""); setCouponCode(""); idempotencyKey.current = null; }}>Hiq</button>
                  </p>
                )}
              </div>
            )}

            <dl className={styles.totals}>
              <div className={styles.totalRow}><dt className={styles.totalLabel}>Nëntotali</dt><dd className={styles.totalValue}>{formatPrice(preview?.subtotalMinor ?? subtotalAmount, currency)}</dd></div>
              {items.length > 0 && (
                <div className={styles.totalRow}>
                  <dt className={styles.totalLabel}>Dërgesa <span className={styles.totalNote}>(për çdo dyqan)</span></dt>
                  <dd className={styles.totalValue}>
                    {(preview ? preview.shippingMinor : shipping)
                      ? formatPrice(preview ? preview.shippingMinor : shipping, currency)
                      : <span className={styles.free}>Falas</span>}
                  </dd>
                </div>
              )}
              {preview && preview.discountMinor > 0 && (
                <div className={styles.discountRow}><dt>Zbritja ({preview.couponCode})</dt><dd className={styles.totalValue}>−{formatPrice(preview.discountMinor, currency)}</dd></div>
              )}
              <div className={styles.grandTotal}>
                <dt className={styles.grandLabel}>Totali</dt>
                <dd className={styles.grandValue}>{formatPrice(items.length ? total : 0, currency)}</dd>
              </div>
              {items.length > 0 && (
                <p className={styles.vatNote}>
                  {preview ? `Përfshirë TVSH: ${formatPrice(preview.vatMinor, currency)}` : "Po llogarisim totalin përfundimtar…"}
                </p>
              )}
            </dl>

            <div className={styles.summarySection}>
              {error && <Alert tone="danger" role="alert" className={styles.submitError}><AlertCircle aria-hidden="true" />{error}</Alert>}
              {busy && (
                <p className={styles.processing} role="status">
                  Mos mbyll ose rifresko faqen derisa të përfundojë regjistrimi i porosisë.
                </p>
              )}
              <Button type="submit" variant="cta" size="lg" block disabled={busy || items.length === 0}>
                {busy ? <Loader2 className={styles.spinner} aria-hidden="true" /> : <Lock aria-hidden="true" />}
                {busy
                  ? (payment === "raiffeisen" ? "Po përgatisim pagesën…" : isInstallment(payment) ? "Po regjistrojmë kërkesën…" : "Po regjistrojmë porosinë…")
                  : (payment === "raiffeisen" ? "Vazhdo te Raiffeisen" : isInstallment(payment) ? "Dërgo kërkesën për këste" : "Konfirmo porosinë")}
              </Button>
              <p className={styles.terms}>Duke vazhduar, pranon <Link href="/kushtet" target="_blank">Kushtet e përdorimit<span className="sr-only"> (hapet në skedë të re)</span></Link> dhe <Link href="/privatesia" target="_blank">Politikën e privatësisë<span className="sr-only"> (hapet në skedë të re)</span></Link>.</p>
            </div>
          </div>
          <ul className={styles.assurances}>
            <li className={styles.assurance}><ShieldCheck className={styles.assuranceIcon} aria-hidden="true" /> Çmimi dhe stoku verifikohen para regjistrimit të porosisë</li>
            <li className={styles.assurance}><Truck className={styles.assuranceIcon} aria-hidden="true" /> Çdo dyqan dërgon paketën e vet me numër gjurmimi</li>
            <li className={styles.assurance}><RotateCcw className={styles.assuranceIcon} aria-hidden="true" /> Kthimet kërkohen nga faqja e porosisë</li>
          </ul>
        </aside>
      </form>
    </>
  );
}
