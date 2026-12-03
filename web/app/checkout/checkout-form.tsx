"use client";

import Link from "next/link";
import { FormEvent, useEffect, useRef, useState } from "react";
import { getCheckoutIdempotencyKey, saveGuestOrderTracking, useCart } from "../cart-provider";
import {
  AlertCircle, Banknote, CheckCircle2, Clock, CreditCard, Landmark, Loader2, Lock, MapPin, PackageSearch,
  RotateCcw, ShieldCheck, TicketPercent, Truck, UserRound, Wallet,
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

  const sectionClass = "rounded-lg border border-line bg-surface p-5 sm:p-6 disabled:opacity-70";
  const sectionTitle = (step: number, title: string, icon: React.ReactNode) => (
    <legend className="float-left mb-5 flex w-full items-center gap-3">
      <span className="tabular grid size-7 place-items-center rounded-full bg-brand-700 text-[13px] font-bold text-white" aria-hidden="true">{step}</span>
      <span className="text-[17px] font-bold text-ink">{title}</span>
      <span className="ml-auto text-muted [&_svg]:size-5" aria-hidden="true">{icon}</span>
    </legend>
  );
  const paymentCard = (
    option: { id: PaymentMethod; title: string; text: string; badge: string },
    icon: React.ReactNode,
    disabled = false,
    titleOverride?: string,
    textOverride?: string,
  ) => (
    <label
      key={option.id}
      className={cn(
        "relative flex cursor-pointer items-start gap-3 rounded-lg border-2 p-4 transition-colors has-[:focus-visible]:ring-3 has-[:focus-visible]:ring-brand-600/25",
        payment === option.id ? "border-brand-700 bg-brand-50/60" : "border-line hover:border-line-strong",
        disabled && "cursor-not-allowed opacity-60 hover:border-line",
      )}
    >
      <input
        type="radio"
        name="payment"
        value={option.id}
        checked={payment === option.id}
        disabled={disabled}
        className="mt-1 size-4 accent-brand-700"
        onChange={() => { setPayment(option.id); idempotencyKey.current = null; }}
      />
      <span className="min-w-0 flex-1">
        <span className="block text-[14.5px] font-semibold text-ink">{titleOverride ?? option.title}</span>
        <span className="mt-0.5 block text-[13px] text-muted">{textOverride ?? option.text}</span>
      </span>
      <span className="grid size-10 shrink-0 place-items-center rounded-md border border-line bg-surface text-brand-700 [&_svg]:size-5" aria-hidden="true">{icon}</span>
    </label>
  );

  if (!ready) {
    return (
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_380px]" role="status" aria-label="Po ngarkojmë përmbledhjen e porosisë">
        <Skeleton className="h-96 w-full" />
        <Skeleton className="h-72 w-full" />
      </div>
    );
  }
  if (hasMixedCurrencies) return (
    <div className="rounded-lg border border-line bg-surface">
      <EmptyState
        icon={<AlertCircle aria-hidden="true" />}
        title="Monedhat e shportës nuk përputhen"
        description="Porosia duhet të përdorë një monedhë të vetme. Hiq produktet në monedhë tjetër për të vazhduar."
        action={<ButtonLink href="/cart" variant="primary">Kthehu te shporta</ButtonLink>}
      />
    </div>
  );
  if (placed) return (
    <div className="mx-auto max-w-2xl space-y-5">
      <CheckoutSteps current={3} />
      <div className="rounded-xl border border-line bg-surface p-6 text-center shadow-card sm:p-10" role="status">
        <span className={cn("mx-auto grid size-16 place-items-center rounded-full", fraudReviewPending ? "bg-warning-50 text-warning-600" : "bg-success-50 text-success-600")} aria-hidden="true">
          {fraudReviewPending ? <Clock className="size-8" /> : <CheckCircle2 className="size-8" />}
        </span>
        <h2 className="mt-4 text-2xl font-bold tracking-tight text-ink">Faleminderit për porosinë!</h2>
        <p className="mt-1 text-[15px] font-semibold text-brand-700">
          {fraudReviewPending ? "Porosia po verifikohet" : isInstallment(placedPayment) ? "Kërkesa për financim u regjistrua" : "Kërkesa për porosi u pranua"}
        </p>
        <p className="mx-auto mt-2 max-w-md text-[14.5px] text-muted">
          {fraudReviewPending
            ? "Porosia është në pritje të një verifikimi shtesë. Nuk do të kërkohet pagesë derisa verifikimi të përfundojë."
            : isInstallment(placedPayment)
              ? "Porosia është në pritje të aprovimit të financimit nga banka e zgjedhur. Ekipi do të lidhet me ty për hapat e ardhshëm."
              : "Porosia po përgatitet. Do të marrësh njoftime me email për çdo ndryshim të statusit."}
        </p>
        {cartUpdateWarning && <Alert tone="warning" role="alert" className="mt-4 text-left">{cartUpdateWarning}</Alert>}
        <div className="mx-auto mt-6 max-w-sm rounded-lg border border-dashed border-line-strong bg-canvas px-4 py-3">
          <p className="text-[12.5px] text-muted">Referenca e porosisë</p>
          <p className="mt-0.5 break-all font-mono text-[14px] font-semibold text-ink">{confirmationNumber}</p>
        </div>
        <div className="mt-6 flex flex-col justify-center gap-2 sm:flex-row">
          <ButtonLink href={`/orders/track?reference=${encodeURIComponent(confirmationNumber)}`} variant="primary" size="lg">
            <PackageSearch aria-hidden="true" /> Gjurmo porosinë
          </ButtonLink>
          <ButtonLink href="/" variant="secondary" size="lg">Vazhdo blerjen</ButtonLink>
        </div>
        {placedPayment === "cod" && !fraudReviewPending && (
          <p className="mt-5 flex items-center justify-center gap-2 text-[13px] text-muted">
            <Banknote className="size-4" aria-hidden="true" /> Përgatit pagesën me para në dorë për korrierin.
          </p>
        )}
      </div>
    </div>
  );

  return (
    <>
      <div className="mb-5 space-y-5">
        <CheckoutSteps current={2} />
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <h1 id="checkout-title" className="text-2xl font-bold tracking-tight text-ink sm:text-[28px]">Përfundo porosinë</h1>
            <p className="mt-1 text-[14px] text-muted">
              {signedIn ? "Je i kyçur; të dhënat u plotësuan nga llogaria jote." : "Porosit si mysafir, llogaria nuk kërkohet."}{" "}
              {!signedIn && <Link href="/login?next=%2Fcheckout" className="font-semibold text-brand-700 hover:underline">Hyr në llogari</Link>}
            </p>
          </div>
          <p className="flex items-center gap-1.5 text-[13px] font-medium text-success-700">
            <Lock className="size-4" aria-hidden="true" /> Lidhje e sigurt
          </p>
        </div>
      </div>
      <form ref={formRef} className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_380px]" onSubmit={submit} aria-busy={busy} aria-labelledby="checkout-title">
        <div className="min-w-0 space-y-4">
          <fieldset disabled={busy} className={sectionClass}>
            {sectionTitle(1, "Të dhënat e kontaktit", <UserRound />)}
            <div className="clear-both grid gap-4 sm:grid-cols-2">
              <Field label="Emri dhe mbiemri" htmlFor="checkout-name">
                <Input id="checkout-name" required name="name" autoComplete="name" placeholder="Arta Krasniqi" />
              </Field>
              <Field label="Email" htmlFor="checkout-email" hint="Konfirmimi dhe njoftimet dërgohen këtu.">
                <Input id="checkout-email" required type="email" name="email" autoComplete="email" placeholder="arta@email.com" />
              </Field>
              <Field label="Numri i telefonit" htmlFor="checkout-phone" hint="Korrieri të telefonon para dorëzimit." className="sm:col-span-2">
                <Input id="checkout-phone" required type="tel" name="phone" autoComplete="tel" placeholder="+383 44 000 000" />
              </Field>
            </div>
            <label className="mt-4 flex items-center gap-2.5 text-[13.5px] text-ink-soft">
              <input type="checkbox" defaultChecked className="size-4 accent-brand-700" /> Më dërgo njoftime për statusin e porosisë me email
            </label>
          </fieldset>

          <fieldset disabled={busy} className={sectionClass}>
            {sectionTitle(2, "Adresa e dërgesës", <MapPin />)}
            <div className="clear-both grid gap-4 sm:grid-cols-2">
              {savedAddresses.length > 0 && (
                <Field label="Adresa e ruajtur" htmlFor="checkout-saved-address" className="sm:col-span-2">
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
              <Field label="Adresa" htmlFor="checkout-address" className="sm:col-span-2">
                <Input id="checkout-address" required name="address" autoComplete="street-address" placeholder="Rruga, numri i banesës / shtëpisë" />
              </Field>
              <Field label="Qyteti" htmlFor="checkout-city">
                <Input id="checkout-city" required name="city" autoComplete="address-level2" placeholder="Prishtinë" />
              </Field>
              <Field label="Kodi postar" htmlFor="checkout-postal" optional>
                <Input id="checkout-postal" name="postalCode" autoComplete="postal-code" placeholder="10000" />
              </Field>
              <Field label="Udhëzim për korrierin" htmlFor="checkout-note" optional className="sm:col-span-2">
                <Textarea id="checkout-note" name="note" placeholder="Më telefono para dorëzimit" rows={2} />
              </Field>
            </div>
            {!signedIn && (
              <label className="mt-4 flex items-center gap-2.5 text-[13.5px] text-ink-soft">
                <input type="checkbox" className="size-4 accent-brand-700" checked={rememberDetails} onChange={(event) => {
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
              </label>
            )}
            {signedIn && <Link className="mt-4 inline-block text-[13.5px] font-semibold text-brand-700 hover:underline" href="/account#adresat">Menaxho adresat e ruajtura</Link>}
          </fieldset>

          <fieldset disabled={busy} className={sectionClass}>
            {sectionTitle(3, "Mënyra e pagesës", <Wallet />)}
            <div className="clear-both space-y-3" role="radiogroup" aria-label="Mënyra e pagesës">
              {deliveryOptions.map((option) => paymentCard(option, <Banknote />))}
              {cardOptions.map((option) => {
                const disabled = !raiffeisenAvailable;
                return paymentCard(
                  option,
                  <CreditCard />,
                  disabled,
                  disabled ? `${option.title} (së shpejti)` : option.title,
                  disabled ? "Pagesa me kartë do të aktivizohet pas konfirmimit tregtar me bankën." : option.text,
                );
              })}
              {installmentsEnabled && (
                <div className="space-y-3 pt-2">
                  <p className="text-[13px] font-semibold text-ink-soft">Paguaj me këste</p>
                  {installmentOptions.map((option) => paymentCard(option, <Landmark />))}
                </div>
              )}
            </div>
            {payment === "raiffeisen" && (
              <Alert tone="info" className="mt-4"><ShieldCheck aria-hidden="true" />Pagesa kryhet në faqen e sigurt të bankës. ShopClass nuk mbledh të dhënat e kartelës.</Alert>
            )}
            {payment === "cod" && (
              <p className="mt-4 text-[13px] text-muted">Paguan me para në dorë korrierit kur merr çdo paketë.</p>
            )}
            {isInstallment(payment) && (
              <Alert tone="warning" className="mt-4">Kërkesa e financimit nuk është miratim i bankës. Miratimi përfundimtar dhe kushtet e kësteve konfirmohen nga banka.</Alert>
            )}
          </fieldset>
        </div>

        <aside className="space-y-3 lg:sticky lg:top-36" aria-labelledby="order-summary-title">
          <div className="rounded-lg border border-line bg-surface shadow-card">
            <div className="flex items-center justify-between border-b border-line px-5 py-4">
              <h2 id="order-summary-title" className="text-[17px] font-bold text-ink">Porosia jote</h2>
              <Link href="/cart" className="text-[13px] font-semibold text-brand-700 hover:underline">Ndrysho</Link>
            </div>
            {items.length ? (
              <ul className="max-h-72 divide-y divide-line overflow-y-auto px-5">
                {items.map(({ product, quantity }) => (
                  <li key={product.id} className="flex gap-3 py-3">
                    <span className="relative size-14 shrink-0 overflow-hidden rounded-md border border-line">
                      <ProductArtwork product={product} />
                      <span className="tabular absolute -right-0 -top-0 grid h-5 min-w-5 place-items-center rounded-bl-md bg-ink px-1 text-[11px] font-bold text-white">{quantity}</span>
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="line-clamp-2 text-[13.5px] font-medium leading-snug text-ink">{product.name}</span>
                      <span className="block text-[12px] text-muted">{quantity} × {formatPrice(product.priceMinor, product.currency)} · {product.merchantName}</span>
                      <PriceReferenceNote product={product} />
                    </span>
                    <strong className="tabular shrink-0 text-[13.5px] font-semibold text-ink">{formatPrice(product.priceMinor * quantity, product.currency)}</strong>
                  </li>
                ))}
              </ul>
            ) : <p className="px-5 py-4 text-[14px] text-muted">Shporta jote është bosh.</p>}

            {items.length > 0 && (
              <div className="border-t border-line px-5 py-4">
                <label htmlFor="coupon-code" className="mb-1.5 flex items-center gap-1.5 text-[13px] font-semibold text-ink-soft">
                  <TicketPercent className="size-4" aria-hidden="true" /> Kodi i kuponit
                </label>
                <div className="flex gap-2">
                  <Input id="coupon-code" className="h-10 font-mono text-[14px] uppercase" value={couponInput} maxLength={40} autoComplete="off"
                    placeholder="KODI"
                    onChange={(event) => setCouponInput(event.currentTarget.value.toUpperCase())} />
                  <Button variant="secondary" onClick={() => { setCouponCode(couponInput.trim()); idempotencyKey.current = null; }}>Apliko</Button>
                </div>
                {couponCode && !previewError && preview?.couponCode && (
                  <p className="mt-2 flex items-center justify-between text-[12.5px] font-medium text-success-700">
                    <span className="flex items-center gap-1"><CheckCircle2 className="size-3.5" aria-hidden="true" /> Kuponi {preview.couponCode} u aplikua</span>
                    <button className="text-muted underline hover:text-ink" type="button" onClick={() => { setCouponInput(""); setCouponCode(""); idempotencyKey.current = null; }}>Hiq</button>
                  </p>
                )}
                {couponCode && previewError && (
                  <p className="mt-2 flex items-center justify-between gap-2 text-[12.5px] font-medium text-danger-600" role="alert">
                    {previewError}
                    <button className="shrink-0 text-muted underline hover:text-ink" type="button" onClick={() => { setCouponInput(""); setCouponCode(""); idempotencyKey.current = null; }}>Hiq</button>
                  </p>
                )}
              </div>
            )}

            <dl className="space-y-2 border-t border-line px-5 py-4 text-[14px]">
              <div className="flex justify-between gap-4"><dt className="text-ink-soft">Nëntotali</dt><dd className="tabular font-medium">{formatPrice(preview?.subtotalMinor ?? subtotalAmount, currency)}</dd></div>
              {items.length > 0 && (
                <div className="flex justify-between gap-4">
                  <dt className="text-ink-soft">Dërgesa <span className="text-[12px] text-muted">(për çdo dyqan)</span></dt>
                  <dd className="tabular font-medium">
                    {(preview ? preview.shippingMinor : shipping)
                      ? formatPrice(preview ? preview.shippingMinor : shipping, currency)
                      : <span className="text-success-700">Falas</span>}
                  </dd>
                </div>
              )}
              {preview && preview.discountMinor > 0 && (
                <div className="flex justify-between gap-4 text-success-700"><dt>Zbritja ({preview.couponCode})</dt><dd className="tabular font-medium">−{formatPrice(preview.discountMinor, currency)}</dd></div>
              )}
              <div className="flex items-baseline justify-between gap-4 border-t border-line pt-3">
                <dt className="text-[15px] font-bold text-ink">Totali</dt>
                <dd className="tabular text-[22px] font-extrabold text-ink">{formatPrice(items.length ? total : 0, currency)}</dd>
              </div>
              {items.length > 0 && (
                <p className="text-right text-[12px] text-muted">
                  {preview ? `Përfshirë TVSH: ${formatPrice(preview.vatMinor, currency)}` : "Po llogarisim totalin përfundimtar…"}
                </p>
              )}
            </dl>

            <div className="border-t border-line px-5 py-4">
              {error && <Alert tone="danger" role="alert" className="mb-3"><AlertCircle aria-hidden="true" />{error}</Alert>}
              {busy && (
                <p className="mb-3 text-[12.5px] font-medium text-warning-600" role="status">
                  Mos mbyll ose rifresko faqen derisa të përfundojë regjistrimi i porosisë.
                </p>
              )}
              <Button type="submit" variant="cta" size="lg" block disabled={busy || items.length === 0}>
                {busy ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Lock aria-hidden="true" />}
                {busy
                  ? (payment === "raiffeisen" ? "Po përgatisim pagesën…" : isInstallment(payment) ? "Po regjistrojmë kërkesën…" : "Po regjistrojmë porosinë…")
                  : (payment === "raiffeisen" ? "Vazhdo te Raiffeisen" : isInstallment(payment) ? "Dërgo kërkesën për këste" : "Konfirmo porosinë")}
              </Button>
              <p className="mt-3 text-center text-[12px] text-muted">Duke vazhduar, pranon Kushtet e përdorimit dhe Politikën e privatësisë.</p>
            </div>
          </div>
          <ul className="space-y-2 rounded-lg border border-line bg-surface p-4 text-[12.5px] text-ink-soft">
            <li className="flex items-center gap-2"><ShieldCheck className="size-4 shrink-0 text-success-600" aria-hidden="true" /> Çmimi dhe stoku verifikohen para regjistrimit të porosisë</li>
            <li className="flex items-center gap-2"><Truck className="size-4 shrink-0 text-success-600" aria-hidden="true" /> Çdo dyqan dërgon paketën e vet me numër gjurmimi</li>
            <li className="flex items-center gap-2"><RotateCcw className="size-4 shrink-0 text-success-600" aria-hidden="true" /> Kthimet kërkohen nga faqja e porosisë</li>
          </ul>
        </aside>
      </form>
    </>
  );
}
