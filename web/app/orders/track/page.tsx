"use client";

import { FormEvent, useEffect, useRef, useState } from "react";
import {
  AlertCircle, CheckCircle2, ClipboardCheck, Copy, Download, Loader2, Mail, PackageOpen, PackageSearch, RefreshCw, RotateCcw, Search,
} from "@/components/icons";
import { Button, ButtonLink } from "@/components/ui/button";
import { Alert, Badge, Field, Input, NativeSelect, Textarea, fieldHintId } from "@/components/ui/primitives";
import { cn } from "@/lib/cn";
import { getGuestOrderTracking } from "../../cart-provider";
import { formatPrice } from "../../format-price";
import { OrderLineList, orderDate, type OrderLine } from "../../order-lines";
import {
  returnDeadline, returnReasonLabel, returnReasons, returnRefusalMessage, returnStatusLabel, type ReturnRequest,
} from "../../return-requests";

type TrackedOrder = {
  id: string;
  checkoutId?: string;
  status: string;
  totalMinor?: number;
  currency?: string;
  createdAt?: string;
  lines?: OrderLine[];
};

type OrderDocument = {
  id: string;
  number?: string;
  documentType?: "INVOICE" | "CREDIT_NOTE";
  issuerName?: string;
  totalMinor: number;
  currency: string;
};

type LinkedReturn = { delivered: boolean; returnBy?: string; request: ReturnRequest | null };

/**
 * Whether a link token says it opens the order's invoices, credit notes and
 * return request (sent in delivered, invoice and refund emails). Only a hint
 * to skip pointless requests: the services check the signed scope themselves.
 */
function isDocumentsLink(token: string) {
  try {
    const payload = token.split(".")[0].replace(/-/g, "+").replace(/_/g, "/");
    return atob(payload).endsWith("|documents");
  } catch {
    return false;
  }
}

function orderLabel(status: string) {
  return ({
    PENDING_INVENTORY: "Po konfirmohet",
    PENDING_FRAUD_REVIEW: "Po verifikohet",
    PENDING_PAYMENT: "Në pritje të pagesës",
    PENDING_FINANCE_APPROVAL: "Në pritje të aprovimit për këste",
    CONFIRMED: "E konfirmuar — paguhet në dorëzim",
    PAID: "U pagua",
    REFUNDED: "U rimbursua",
    CANCELLED: "U anulua",
    FAILED: "Nuk u përfundua",
  } as Record<string, string>)[status] ?? status;
}

export default function GuestOrderTrackingPage() {
  const [reference, setReference] = useState("");
  const [key, setKey] = useState("");
  const [order, setOrder] = useState<TrackedOrder | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [checked, setChecked] = useState(false);
  const [copied, setCopied] = useState("");
  const [linkToken, setLinkToken] = useState("");
  const [documents, setDocuments] = useState<OrderDocument[]>([]);
  const [linkedReturn, setLinkedReturn] = useState<LinkedReturn | null>(null);

  // The URL and the locally saved order key exist only in the browser, so read
  // them after hydration (reading during render left the fields empty on a
  // server-rendered page load).
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    // A signed link from an order email opens the order directly.
    const token = params.get("t")?.trim() ?? "";
    if (token) {
      queueMicrotask(() => {
        setLinkToken(token);
        void lookupByLink(token);
      });
      return;
    }
    const initialReference = params.get("reference")?.trim() ?? "";
    if (!initialReference) return;
    const initialKey = getGuestOrderTracking(initialReference)?.key ?? "";
    queueMicrotask(() => {
      setReference(initialReference);
      setKey(initialKey);
      if (initialKey) void lookup(initialReference, initialKey);
    });
  }, []);

  async function lookupByLink(token: string) {
    setLoading(true);
    setError("");
    setChecked(true);
    setOrder(null);
    setDocuments([]);
    setLinkedReturn(null);
    try {
      const response = await fetch(`/api/orders/track?t=${encodeURIComponent(token)}`, { cache: "no-store" });
      if (!response.ok) {
        setError(response.status === 404
          ? "Lidhja e gjurmimit nuk është e vlefshme ose ka skaduar. Përdor referencën dhe çelësin e porosisë, ose hyr në llogari."
          : "Statusi i porosisë nuk u ngarkua tani. Provo përsëri.");
        return;
      }
      setOrder(await response.json() as TrackedOrder);
      if (isDocumentsLink(token)) {
        // The order is shown either way; if this fails the documents stay
        // reachable from the email.
        const query = `?t=${encodeURIComponent(token)}`;
        const [documentsResponse, returnResponse] = await Promise.all([
          fetch(`/api/orders/track/documents${query}`, { cache: "no-store" }).catch(() => null),
          fetch(`/api/orders/track/returns${query}`, { cache: "no-store" }).catch(() => null),
        ]);
        const items = documentsResponse?.ok ? await documentsResponse.json().catch(() => []) as OrderDocument[] : [];
        setDocuments(Array.isArray(items) ? items : []);
        if (returnResponse?.ok) setLinkedReturn(await returnResponse.json().catch(() => null) as LinkedReturn | null);
      }
    } catch {
      setError("Nuk u lidhëm me shërbimin e porosive. Provo përsëri.");
    } finally {
      setLoading(false);
    }
  }

  async function lookup(checkoutId: string, idempotencyKey: string) {
    if (!checkoutId.trim() || !idempotencyKey.trim()) {
      setError("Vendos referencën dhe çelësin e porosisë.");
      return;
    }
    setLoading(true);
    setError("");
    setChecked(true);
    setOrder(null);
    try {
      const response = await fetch("/api/orders", {
        headers: { "idempotency-key": idempotencyKey.trim() },
        cache: "no-store",
      });
      if (!response.ok) {
        setError(response.status === 401
          ? "Referenca ose çelësi i porosisë nuk përputhen."
          : "Statusi i porosisë nuk u ngarkua tani. Provo përsëri.");
        return;
      }
      const orders = await response.json() as TrackedOrder[];
      const match = Array.isArray(orders)
        ? orders.find((item) => item.checkoutId === checkoutId)
        : undefined;
      if (!match) {
        setError("Porosia ende po përpunohet. Rifresko pas pak sekondash.");
        return;
      }
      setOrder(match);
    } catch {
      setError("Nuk u lidhëm me shërbimin e porosive. Provo përsëri.");
    } finally {
      setLoading(false);
    }
  }

  async function copyText(value: string, label: string) {
    if (!value) return;
    try {
      await navigator.clipboard.writeText(value);
      setCopied(label);
      window.setTimeout(() => setCopied(""), 2_000);
    } catch {
      setCopied("Nuk u kopjua");
    }
  }

  function timelineStep(status: string) {
    if (["CONFIRMED", "PAID", "REFUNDED"].includes(status)) return 3;
    if (status !== "CANCELLED" && status !== "FAILED") return 2;
    return 0;
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setLinkToken("");
    setDocuments([]);
    setLinkedReturn(null);
    void lookup(reference, key);
  }

  const step = order ? timelineStep(order.status) : 0;
  const ended = order?.status === "CANCELLED" || order?.status === "FAILED";

  return (
    <main className="container-page pb-6 pt-6 sm:pt-10">
      <div className="mx-auto grid max-w-5xl items-start gap-6 lg:grid-cols-[minmax(0,1fr)_340px]">
        <section className="rounded-xl border border-line bg-surface p-6 shadow-card sm:p-8" aria-labelledby="track-title">
          <span className="grid size-12 place-items-center rounded-full bg-brand-50 text-brand-700" aria-hidden="true">
            <PackageSearch className="size-6" />
          </span>
          <h1 id="track-title" className="mt-4 text-2xl font-bold tracking-tight text-ink">Gjurmo porosinë</h1>
          <p className="mt-1 text-[14.5px] text-muted">Kontrollo statusin e porosisë pa llogari, me referencën dhe çelësin e porosisë.</p>

          <form onSubmit={submit} className="mt-6 space-y-4">
            <Field label="Referenca e porosisë" htmlFor="track-reference">
              <div className="flex gap-2">
                <Input
                  id="track-reference"
                  required
                  className="font-mono text-[14px]"
                  value={reference}
                  onChange={(event) => setReference(event.target.value)}
                  placeholder="2f4c…"
                />
                {reference && (
                  <Button variant="secondary" size="icon" onClick={() => void copyText(reference, "Referenca")} aria-label="Kopjo referencën">
                    <Copy aria-hidden="true" />
                  </Button>
                )}
              </div>
            </Field>
            <Field label="Çelësi i porosisë" htmlFor="track-key" hint="ID privat që u ruajt në këtë pajisje gjatë porosisë.">
              <div className="flex gap-2">
                <Input
                  id="track-key"
                  aria-describedby={fieldHintId("track-key")}
                  required
                  className="font-mono text-[14px]"
                  value={key}
                  onChange={(event) => setKey(event.target.value)}
                  placeholder="ID privat i përdorur gjatë porosisë"
                />
                {key && (
                  <Button variant="secondary" size="icon" onClick={() => void copyText(key, "Çelësi")} aria-label="Kopjo çelësin">
                    <Copy aria-hidden="true" />
                  </Button>
                )}
              </div>
            </Field>
            <p className="text-[13px] font-medium text-success-700 empty:hidden" role="status">
              {copied ? (copied === "Nuk u kopjua" ? copied : `${copied} u kopjua.`) : ""}
            </p>
            <Button type="submit" variant="primary" size="lg" block disabled={loading}>
              {loading ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Search aria-hidden="true" />}
              {loading ? "Po kontrollojmë…" : "Shfaq statusin"}
            </Button>
          </form>

          {error && <Alert tone="danger" role="alert" className="mt-5"><AlertCircle aria-hidden="true" />{error}</Alert>}

          <p className="sr-only" role="status">
            {loading ? "" : order ? `Porosia #${order.id.slice(0, 8).toUpperCase()}: ${orderLabel(order.status)}.` : ""}
          </p>

          {order && (
            <section className="mt-6 rounded-lg border border-line" aria-labelledby="tracked-order-title">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-canvas px-5 py-3">
                <h2 id="tracked-order-title" className="font-mono text-[13.5px] font-semibold text-ink">Porosia #{order.id.slice(0, 8).toUpperCase()}</h2>
                <Badge tone={ended ? "danger" : step >= 3 ? "success" : "brand"}>{orderLabel(order.status)}</Badge>
              </div>
              {!ended ? (
                <ol className="grid grid-cols-3 gap-2 px-5 py-6" aria-label="Përparimi i porosisë">
                  {[
                    { label: "U regjistrua", icon: ClipboardCheck },
                    { label: "Po përpunohet", icon: PackageOpen },
                    { label: "U përfundua", icon: CheckCircle2 },
                  ].map(({ label, icon: Icon }, index) => {
                    const done = step >= index + 1;
                    return (
                      <li key={label} className="relative flex flex-col items-center text-center">
                        {index > 0 && (
                          <span className={cn("absolute right-1/2 top-5 h-0.5 w-full", done ? "bg-success-600" : "bg-line")} aria-hidden="true" />
                        )}
                        <span className={cn("relative grid size-10 place-items-center rounded-full", done ? "bg-success-600 text-white" : "border-2 border-line bg-surface text-muted")} aria-hidden="true">
                          <Icon className="size-5" />
                        </span>
                        <span className={cn("mt-2 text-[12.5px] font-semibold", done ? "text-ink" : "text-muted")}>
                          {label}
                          <span className="sr-only">{done ? " (përfunduar)" : " (në pritje)"}</span>
                        </span>
                      </li>
                    );
                  })}
                </ol>
              ) : (
                <p className="px-5 py-5 text-[14px] text-muted">Kjo porosi nuk është më aktive. Nëse ke pyetje, na kontakto me referencën e saj.</p>
              )}
              {(order.lines?.length ?? 0) > 0 && (
                <div className="border-t border-line px-5 py-2">
                  <OrderLineList lines={order.lines ?? []} currency={order.currency ?? "EUR"} />
                  {typeof order.totalMinor === "number" && (
                    <p className="flex justify-between border-t border-line py-2.5 text-[14px] font-bold text-ink">
                      <span>Totali{order.createdAt ? <span className="ml-2 text-[12.5px] font-normal text-muted">· {orderDate(order.createdAt)}</span> : null}</span>
                      <span className="tabular">{formatPrice(order.totalMinor, order.currency ?? "EUR")}</span>
                    </p>
                  )}
                </div>
              )}
              {documents.length > 0 && (
                <div className="border-t border-line px-5 py-3">
                  <h3 className="text-[14px] font-bold text-ink">Faturat dhe notat e kreditit</h3>
                  <ul className="mt-2 divide-y divide-line">
                    {documents.map((document) => (
                      <li key={document.id} className="flex flex-wrap items-center justify-between gap-2 py-2 text-[13.5px]">
                        <span>
                          <span className="font-semibold text-ink">
                            {document.documentType === "CREDIT_NOTE" ? "Notë krediti " : "Fatura "}{document.number}
                          </span>
                          {document.issuerName && <span className="block text-[12.5px] text-muted">Shitësi: {document.issuerName}</span>}
                        </span>
                        <span className="flex items-center gap-3">
                          <span className="tabular font-semibold text-ink">{formatPrice(document.totalMinor, document.currency)}</span>
                          <a
                            className="-mr-2 inline-flex min-h-10 items-center gap-1.5 rounded-md px-2 font-semibold text-brand-700 hover:underline"
                            href={`/api/orders/track/documents/${encodeURIComponent(document.id)}?t=${encodeURIComponent(linkToken)}`}
                            aria-label={`Shkarko PDF ${document.documentType === "CREDIT_NOTE" ? "e notës së kreditit" : "e faturës"} ${document.number ?? ""}`}
                          >
                            <Download className="size-4" aria-hidden="true" /> PDF
                          </a>
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
              {linkedReturn?.delivered && (
                <GuestReturn
                  token={linkToken}
                  returnBy={linkedReturn.returnBy}
                  request={linkedReturn.request}
                  onRequested={(request) => setLinkedReturn({ ...linkedReturn, request })}
                />
              )}
              <div className="border-t border-line px-5 py-3">
                <Button variant="ghost" size="sm" disabled={loading} onClick={() => void (linkToken ? lookupByLink(linkToken) : lookup(reference, key))}>
                  <RefreshCw aria-hidden="true" /> Rifresko statusin
                </Button>
              </div>
            </section>
          )}
          {checked && !loading && !error && !order && <p className="mt-5 text-[14px] text-muted" role="status">Porosia ende po përpunohet.</p>}
        </section>

        <aside className="space-y-3">
          <div className="rounded-xl border border-line bg-surface p-5">
            <h2 className="text-[15px] font-bold text-ink">Ke llogari?</h2>
            <p className="mt-1 text-[13.5px] text-muted">Te llogaria shikon çdo dërgesë me numrin e gjurmimit, faturat dhe kthimet.</p>
            <ButtonLink href="/login?next=%2Faccount" variant="secondary" block className="mt-4">Hyr në llogari</ButtonLink>
          </div>
          <div className="rounded-xl border border-line bg-surface p-5 text-[13.5px] text-muted">
            <h2 className="text-[15px] font-bold text-ink">Ku i gjej të dhënat?</h2>
            <p className="mt-1">Referenca shfaqet pas porosisë. Kur porosit nga kjo pajisje, çelësi plotësohet vetë nga lidhja e konfirmimit.</p>
            <a href="mailto:support@shopclass.al" className="mt-3 inline-flex items-center gap-1.5 font-semibold text-brand-700 hover:underline">
              <Mail className="size-4" aria-hidden="true" /> support@shopclass.al
            </a>
          </div>
        </aside>
      </div>
    </main>
  );
}

/** The return request of a delivered order, opened from a documents link. */
function GuestReturn({ token, returnBy, request, onRequested }: {
  token: string;
  returnBy?: string;
  request: ReturnRequest | null;
  onRequested: (request: ReturnRequest) => void;
}) {
  const [reason, setReason] = useState("");
  const [details, setDetails] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [sent, setSent] = useState(false);
  const summaryRef = useRef<HTMLDivElement>(null);
  const deadline = returnDeadline(returnBy);

  // Sending replaces the form (and its focused button) with the request's
  // status: move focus there so keyboard and screen reader users land on it.
  useEffect(() => {
    if (sent && request) summaryRef.current?.focus();
  }, [sent, request]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!reason) return;
    setBusy(true);
    setError("");
    try {
      const response = await fetch(`/api/orders/track/returns?t=${encodeURIComponent(token)}`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ reason, details }),
      });
      if (!response.ok) {
        const body = await response.json().catch(() => ({})) as { error?: string };
        setError(returnRefusalMessage(response.status, body.error) || (response.status === 404
          ? "Lidhja nuk është më e vlefshme. Na kontakto për kthimin."
          : "Kërkesa nuk u dërgua. Provo përsëri."));
        return;
      }
      setSent(true);
      onRequested(await response.json() as ReturnRequest);
    } catch {
      setError("Lidhja dështoi. Të dhënat mbetën në formular; provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="border-t border-line px-5 py-4" aria-labelledby="guest-return-title">
      <h3 id="guest-return-title" className="flex items-center gap-2 text-[14px] font-bold text-ink">
        <RotateCcw className="size-4" aria-hidden="true" /> Kërko kthim
      </h3>
      {request ? (
        <div ref={summaryRef} tabIndex={-1} className="mt-2 text-[13.5px] focus:outline-none">
          <Badge tone={request.status === "REJECTED" ? "danger" : request.status === "REQUESTED" ? "brand" : "success"}>
            {returnStatusLabel(request.status)}
          </Badge>
          <p className="mt-2 text-muted">{returnReasonLabel(request.reason)}{request.details ? ` · ${request.details}` : ""}</p>
          {request.decisionNote && <p className="mt-1 text-ink">{request.decisionNote}</p>}
        </div>
      ) : deadline && !deadline.open ? (
        <p className="mt-2 text-[13.5px] text-muted">{deadline.text} Për pyetje, na shkruaj te support@shopclass.al.</p>
      ) : (
        <form onSubmit={submit} className="mt-3 space-y-3">
          <p className="text-[13px] text-muted">
            Porosia e dorëzuar mund të shqyrtohet për kthim. Ky hap nuk nis automatikisht rimbursimin.
            {deadline ? ` ${deadline.text}` : ""}
          </p>
          <Field label="Arsyeja e kthimit" htmlFor="guest-return-reason">
            <NativeSelect
              id="guest-return-reason"
              required
              value={reason}
              disabled={busy}
              onChange={(event) => setReason(event.target.value)}
            >
              <option value="">Zgjidh arsyen</option>
              {returnReasons.map(([code, label]) => <option key={code} value={code}>{label}</option>)}
            </NativeSelect>
          </Field>
          <Field label="Detaje (opsionale)" htmlFor="guest-return-details">
            <Textarea
              id="guest-return-details"
              rows={3}
              maxLength={1000}
              value={details}
              disabled={busy}
              onChange={(event) => setDetails(event.target.value)}
            />
          </Field>
          {error && <Alert tone="danger" role="alert"><AlertCircle aria-hidden="true" />{error}</Alert>}
          <Button type="submit" variant="secondary" disabled={busy || !reason}>
            {busy ? <Loader2 className="animate-spin" aria-hidden="true" /> : <RotateCcw aria-hidden="true" />}
            {busy ? "Po dërgohet…" : "Dërgo kërkesën"}
          </Button>
        </form>
      )}
    </section>
  );
}
