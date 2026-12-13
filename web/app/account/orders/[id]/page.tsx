"use client";

import Link from "next/link";
import { ChevronLeft } from "@/components/icons";
import { formatPrice } from "../../../format-price";
import { OrderLineList, orderDate, type OrderLine } from "../../../order-lines";
import OrderReviews from "../../../order-reviews";
import BuyAgainButton from "../../../buy-again";
import {
  cashRefundNote, refundAccountProblem, refundAccountSummary,
  returnDeadline, returnReasonLabel, returnReasons, returnRefusalMessage, returnStatusHint, returnStatusLabel, type ReturnRequest,
} from "../../../return-requests";
import { useEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import styles from "./page.module.css";

type Order = {
  id: string;
  status: string;
  checkoutId?: string;
  paymentMethod?: string;
  totalMinor?: number;
  currency?: string;
  createdAt?: string;
  lines?: OrderLine[];
  breakdown?: { subtotalMinor: number; shippingMinor: number; discountMinor: number; vatMinor: number; couponCode?: string };
};

type Fulfilment = {
  id: string;
  orderId: string;
  status: string;
  courier: string;
  trackingNumber?: string;
  city?: string;
  updatedAt?: string;
  returnBy?: string;
};

function orderLabel(status: string) {
  return ({
    PENDING_INVENTORY: "Po konfirmohet",
    PENDING_FRAUD_REVIEW: "Porosia po verifikohet",
    PENDING_PAYMENT: "Në pritje të pagesës",
    PENDING_FINANCE_APPROVAL: "Në pritje të aprovimit për këste",
    CONFIRMED: "E konfirmuar — paguhet në dorëzim",
    PAID: "U pagua",
    REFUNDED: "U rimbursua",
    CANCELLED: "U anulua",
    FAILED: "Nuk u përfundua",
  } as Record<string, string>)[status] ?? status;
}

function fulfilmentLabel(status: string) {
  return ({
    AWAITING_PAYMENT: "Po pret pagesën",
    READY: "Gati për nisje",
    DISPATCHED: "U nis",
    IN_TRANSIT: "Në rrugë",
    DELIVERED: "U dorëzua",
    CANCELLED: "U anulua",
  } as Record<string, string>)[status] ?? status;
}

function paymentLabel(method?: string) {
  return ({
    COD: "Paguaj gjatë pranimit",
    RAIFFEISEN: "Kartë — Raiffeisen Bank Kosovo",
    INSTALLMENT_NLB: "Këste — NLB",
    INSTALLMENT_RAIFFEISEN: "Këste — Raiffeisen Bank Kosovo",
    INSTALLMENT_TEB: "Këste — TEB",
    INSTALLMENT_PROCREDIT: "Këste — ProCredit Bank",
  } as Record<string, string>)[method ?? ""] ?? "Metoda e pagesës";
}

function orderTimeline(order: Order, fulfilment: Fulfilment | null) {
  const paidStatuses = new Set(["CONFIRMED", "PAID", "REFUNDED"]);
  const fulfilmentStatus = fulfilment?.status ?? "";
  const currentIndex = fulfilmentStatus === "DELIVERED"
    ? 3
    : fulfilmentStatus === "DISPATCHED" || fulfilmentStatus === "IN_TRANSIT"
      ? 2
      : paidStatuses.has(order.status)
        ? 1
        : order.status === "CANCELLED" || order.status === "FAILED"
          ? -1
          : 0;
  const labels = ["Porosia u pranua", "Pagesa u konfirmua", "Paketa u nis", "U dorëzua"];

  return (
    <ol className="order-detail-timeline" aria-label="Hapat e porosisë">
      {labels.map((label, index) => (
        <li key={label} className={index <= currentIndex ? "done" : ""} aria-current={index === currentIndex ? "step" : undefined}>
          <span aria-hidden="true" />
          <b>{label}</b>
        </li>
      ))}
    </ol>
  );
}

export default function OrderDetailPage() {
  const params = useParams<{ id: string }>();
  const [order, setOrder] = useState<Order | null>(null);
  const [fulfilment, setFulfilment] = useState<Fulfilment | null>(null);
  const [returnRequest, setReturnRequest] = useState<ReturnRequest | null>(null);
  const [returnError, setReturnError] = useState("");
  const [returnLoading, setReturnLoading] = useState(false);
  const [paymentError, setPaymentError] = useState("");
  const [paymentStarting, setPaymentStarting] = useState(false);
  const paymentStartInFlight = useRef(false);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [refreshRevision, setRefreshRevision] = useState(0);
  const [error, setError] = useState("");
  const [trackingCopyStatus, setTrackingCopyStatus] = useState("");

  useEffect(() => {
    let active = true;
    Promise.all([
      fetch(`/api/orders/${encodeURIComponent(params.id)}`, { cache: "no-store" }),
      fetch(`/api/fulfilments/${encodeURIComponent(params.id)}`, { cache: "no-store" }),
    ]).then(async ([orderResponse, fulfilmentResponse]) => {
      if (!active) return;
      if (!orderResponse.ok) {
        setError(orderResponse.status === 401 ? "Hyr për të parë porosinë." : "Porosia nuk u gjet.");
        setLoading(false);
        return;
      }
      setOrder(await orderResponse.json());
      const currentFulfilment = fulfilmentResponse.ok ? await fulfilmentResponse.json() as Fulfilment : null;
      setFulfilment(currentFulfilment);
      if (currentFulfilment?.status === "DELIVERED") {
        const returnsResponse = await fetch("/api/returns", { cache: "no-store" });
        if (returnsResponse.ok) {
          const requests = await returnsResponse.json() as ReturnRequest[];
          setReturnRequest(requests.find((item) => item.orderId === params.id) ?? null);
        } else {
          setReturnError("Kërkesat për kthim nuk mund të ngarkohen tani.");
        }
      }
      setLoading(false);
    }).catch(() => {
      if (active) {
        setError("Të dhënat e porosisë nuk mund të ngarkohen tani.");
        setLoading(false);
      }
    }).finally(() => {
      if (active) setRefreshing(false);
    });
    return () => { active = false; };
  }, [params.id, refreshRevision]);

  useEffect(() => {
    if (order?.status !== "PENDING_FRAUD_REVIEW") return;
    let active = true;
    const refresh = async () => {
      try {
        const response = await fetch(`/api/orders/${encodeURIComponent(params.id)}`, { cache: "no-store" });
        if (active && response.ok) setOrder(await response.json());
      } catch {
        // Keep the current review status visible; the next poll can recover.
      }
    };
    const timer = window.setInterval(() => { void refresh(); }, 5_000);
    return () => { active = false; window.clearInterval(timer); };
  }, [order?.status, params.id]);

  async function copyTrackingNumber(trackingNumber: string) {
    setTrackingCopyStatus("");
    try {
      if (!navigator.clipboard) throw new Error("Clipboard unavailable");
      await navigator.clipboard.writeText(trackingNumber);
      setTrackingCopyStatus("Numri u kopjua.");
    } catch {
      setTrackingCopyStatus("Nuk u kopjua. Zgjidhe numrin me dorë.");
    }
  }

  async function startRaiffeisenPayment() {
    if (paymentStartInFlight.current) return;
    paymentStartInFlight.current = true;
    setPaymentStarting(true);
    setPaymentError("");
    const deadline = Date.now() + 30_000;
    try {
      while (Date.now() < deadline) {
        const response = await fetch("/api/payments/raiffeisen-session", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({ orderId: order?.id }),
        });
        const result: { redirectUrl?: string; error?: string } = await response.json();
        if (response.ok && result.redirectUrl) {
          window.location.assign(result.redirectUrl);
          return;
        }
        if (response.status !== 404) {
          setPaymentError(result.error ?? "Nuk mundëm të hapim faqen e sigurt të pagesës.");
          return;
        }
        await new Promise((resolve) => window.setTimeout(resolve, 1_000));
      }
      setPaymentError("Pagesa nuk është ende gati. Rifresko porosinë dhe provo përsëri.");
    } catch {
      setPaymentError("Nuk mundëm të hapim faqen e sigurt të pagesës.");
    } finally {
      paymentStartInFlight.current = false;
      setPaymentStarting(false);
    }
  }

  if (loading) return <main className="auth-page"><section className="account-loading" role="status">Po ngarkojmë porosinë…</section></main>;
  if (error || !order) return (
    <main className="auth-page"><section className="auth-card account-gate">
      <h1>Porosia nuk u gjet</h1>
      <p className="auth-lead">{error || "Porosia nuk ekziston ose nuk të përket."}</p>
      <Link className="button auth-submit" href="/account">Kthehu te porositë</Link>
    </section></main>
  );

  return (
    <main className="account-page">
      <section className="order-detail-shell">
        <Link href="/account" className={styles.backLink}>
          <ChevronLeft className={styles.icon} aria-hidden="true" /> Porositë e mia
        </Link>
        <div className="panel-title">
          <h1>Porosia #{order.id.slice(0, 8).toUpperCase()}</h1>
          <div className="order-detail-heading-actions">
            <span className={`order-detail-status ${order.status.toLowerCase()}`}>{orderLabel(order.status)}</span>
            <button className="text-button" type="button" disabled={refreshing} onClick={() => {
              setRefreshing(true);
              setRefreshRevision((current) => current + 1);
            }}>
              {refreshing ? "Po përditësohet…" : "Përditëso"}
            </button>
          </div>
        </div>

        {(order.lines?.length ?? 0) > 0 && (
          <section className={styles.summary} aria-labelledby="order-items-title">
            <div className={styles.summaryHeader}>
              <h2 id="order-items-title" className={styles.summaryTitle}>Produktet</h2>
              {order.createdAt && <span className={styles.summaryMeta}>Porositur më {orderDate(order.createdAt)}</span>}
            </div>
            <OrderLineList lines={order.lines ?? []} currency={order.currency ?? "EUR"} />
            {order.breakdown && (
              <dl className={styles.totals}>
                <div className={styles.totalRow}><dt className={styles.totalLabel}>Nëntotali</dt><dd className={styles.tabular}>{formatPrice(order.breakdown.subtotalMinor, order.currency ?? "EUR")}</dd></div>
                <div className={styles.totalRow}><dt className={styles.totalLabel}>Dërgesa</dt><dd className={styles.tabular}>{order.breakdown.shippingMinor ? formatPrice(order.breakdown.shippingMinor, order.currency ?? "EUR") : "Falas"}</dd></div>
                {order.breakdown.discountMinor > 0 && (
                  <div className={styles.discountRow}><dt>Zbritja{order.breakdown.couponCode ? ` (${order.breakdown.couponCode})` : ""}</dt><dd className={styles.tabular}>−{formatPrice(order.breakdown.discountMinor, order.currency ?? "EUR")}</dd></div>
                )}
                {typeof order.totalMinor === "number" && (
                  <div className={styles.grandTotal}><dt>Totali</dt><dd className={styles.tabular}>{formatPrice(order.totalMinor, order.currency ?? "EUR")}</dd></div>
                )}
                <div className={styles.vatRow}><dt>Përfshirë TVSH</dt><dd className={styles.tabular}>{formatPrice(order.breakdown.vatMinor, order.currency ?? "EUR")}</dd></div>
              </dl>
            )}
          </section>
        )}

        <div className="order-detail-grid">
          <section>
            <h2>Statusi i porosisë</h2>
            <div className="detail-card">
              {orderTimeline(order, fulfilment)}
              <dl>
                <div><dt>Metoda e pagesës</dt><dd>{paymentLabel(order.paymentMethod)}</dd></div>
                {order.checkoutId && <div><dt>Referenca e kërkesës</dt><dd>{order.checkoutId}</dd></div>}
              </dl>
            </div>
          </section>

          <section>
            <h2>Dërgesa</h2>
            {fulfilment ? (
              <div className="detail-card">
                <dl>
                  <div><dt>Statusi</dt><dd>{fulfilmentLabel(fulfilment.status)}</dd></div>
                  <div><dt>Kurier</dt><dd>{fulfilment.courier || "Po caktohet"}</dd></div>
                  {fulfilment.trackingNumber && <div><dt>Nr. gjurmimit</dt><dd className="tracking-copy">
                    <span>{fulfilment.trackingNumber}</span>
                    <button className="text-button" type="button" onClick={() => void copyTrackingNumber(fulfilment.trackingNumber ?? "")}>
                      Kopjo
                    </button>
                    {trackingCopyStatus && <small role="status">{trackingCopyStatus}</small>}
                  </dd></div>}
                  {fulfilment.city && <div><dt>Qyteti</dt><dd>{fulfilment.city}</dd></div>}
                  {fulfilment.updatedAt && <div><dt>Përditësuar</dt><dd>{new Intl.DateTimeFormat("sq-AL", { dateStyle: "medium", timeStyle: "short" }).format(new Date(fulfilment.updatedAt))}</dd></div>}
                </dl>
              </div>
            ) : (
              <div className="detail-card detail-empty">Informacioni i dërgesës do të shfaqet sapo porosia të jetë gati për përgatitje.</div>
            )}
          </section>
        </div>

        {order.status === "PENDING_FINANCE_APPROVAL" && (
          <p className="policy-note"><b>Financimi po verifikohet.</b><span>Miratimi përfundimtar dhe kushtet e kësteve konfirmohen nga banka e zgjedhur.</span></p>
        )}
        {order.status === "PENDING_FRAUD_REVIEW" && (
          <p className="policy-note"><b>Një verifikim shtesë është në proces.</b><span>Mund ta anulosh porosinë gjatë këtij hapi. Pagesa do të hapet pasi verifikimi të përfundojë.</span></p>
        )}
        {order.status === "PENDING_PAYMENT" && order.paymentMethod === "RAIFFEISEN" && (
          <div className="policy-note">
            <b>Porosia është gati për pagesë.</b>
            <span>Përfundo pagesën në faqen e sigurt të Raiffeisen Bank Kosovo.</span>
            <button className="button" type="button" disabled={paymentStarting} onClick={() => void startRaiffeisenPayment()}>
              {paymentStarting ? "Po hapet pagesa…" : "Vazhdo te pagesa"}
            </button>
            {paymentError && <span role="alert">{paymentError}</span>}
          </div>
        )}
        {fulfilment?.status === "DELIVERED" && (
          <ReturnRequestPanel
            orderId={order.id}
            returnBy={fulfilment.returnBy}
            cash={order.paymentMethod === "COD"}
            request={returnRequest}
            error={returnError}
            loading={returnLoading}
            onSubmit={async (reason, details, account) => {
              setReturnLoading(true);
              setReturnError("");
              try {
                const response = await fetch("/api/returns", {
                  method: "POST",
                  headers: { "content-type": "application/json" },
                  body: JSON.stringify({ orderId: order.id, reason, details, ...account }),
                });
                const body = await response.json();
                if (!response.ok) {
                  setReturnError(returnRefusalMessage(response.status, body.error) || (response.status === 401
                    ? "Hyr përsëri për të kërkuar kthim."
                    : body.error ?? "Kërkesa nuk u dërgua. Provo përsëri."));
                  return;
                }
                setReturnRequest(body as ReturnRequest);
              } catch {
                setReturnError("Lidhja dështoi. Të dhënat u ruajtën në formular; provo përsëri.");
              } finally {
                setReturnLoading(false);
              }
            }}
          />
        )}
        {fulfilment?.status === "DELIVERED" && (order.lines?.length ?? 0) > 0 && <OrderReviews lines={order.lines ?? []} />}
        <div className="order-detail-actions">
          {(order.lines?.length ?? 0) > 0 && <BuyAgainButton lines={order.lines ?? []} />}
          <Link className="outline-button" href="/account">Kthehu te porositë</Link>
          <Link className="text-button" href="/account">Kërko ndihmë</Link>
        </div>
      </section>
    </main>
  );
}

type RefundAccount = { refundIban: string; refundAccountHolder: string };

function ReturnRequestPanel({
  orderId,
  returnBy,
  cash,
  request,
  error,
  loading,
  onSubmit,
}: {
  orderId: string;
  returnBy?: string;
  /** Paid in cash on delivery: the refund goes to a bank account the customer gives. */
  cash: boolean;
  request: ReturnRequest | null;
  error: string;
  loading: boolean;
  onSubmit: (reason: string, details: string, account?: RefundAccount) => Promise<void>;
}) {
  const [reason, setReason] = useState("");
  const [details, setDetails] = useState("");
  const [iban, setIban] = useState("");
  const [holder, setHolder] = useState("");
  const [accountProblem, setAccountProblem] = useState("");
  const [submitted, setSubmitted] = useState(false);
  const ibanRef = useRef<HTMLInputElement>(null);
  const summaryRef = useRef<HTMLDivElement>(null);
  const deadline = returnDeadline(returnBy);

  // Sending replaces the form (and its focused button) with the request's
  // status: move focus there so keyboard and screen reader users land on it.
  useEffect(() => {
    if (submitted && request) summaryRef.current?.focus();
  }, [submitted, request]);

  return (
    <section className="return-panel" aria-labelledby="return-heading">
      <div>
        <h2 id="return-heading">{request ? "Kthimi i porosisë" : "Kërko kthim"}</h2>
        <p>{request
          ? returnStatusHint(request.status)
          : "Porosia e dorëzuar mund të shqyrtohet për kthim. Ky hap nuk nis automatikisht rimbursimin."}</p>
        {deadline && !request && <p>{deadline.text}</p>}
      </div>
      {request ? (
        <div ref={summaryRef} tabIndex={-1} className="return-summary" role="status">
          <strong>
            {returnStatusLabel(request.status)}
          </strong>
          <span>{returnReasonLabel(request.reason)}{request.details ? ` · ${request.details}` : ""}</span>
          {request.decisionNote && <p>{request.decisionNote}</p>}
          {request.refundIbanLast4 && <span>Rimbursimi shkon te {refundAccountSummary(request.refundIbanLast4)}</span>}
        </div>
      ) : deadline && !deadline.open ? null : (
        <form className="return-form" onSubmit={(event) => {
          event.preventDefault();
          if (!reason) return;
          const problem = cash ? refundAccountProblem(iban, holder) : "";
          setAccountProblem(problem);
          if (problem) {
            ibanRef.current?.focus();
            return;
          }
          setSubmitted(true);
          void onSubmit(reason, details, cash ? { refundIban: iban, refundAccountHolder: holder.trim() } : undefined);
        }}>
          <label htmlFor={`return-reason-${orderId}`}>Arsyeja e kthimit</label>
          <select
            id={`return-reason-${orderId}`}
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            required
            disabled={loading}
          >
            <option value="">Zgjidh arsyen</option>
            {returnReasons.map(([code, label]) => <option key={code} value={code}>{label}</option>)}
          </select>
          <label htmlFor={`return-details-${orderId}`}>Detaje <span>(opsionale)</span></label>
          <textarea
            id={`return-details-${orderId}`}
            value={details}
            onChange={(event) => setDetails(event.target.value)}
            maxLength={1000}
            rows={4}
            disabled={loading}
            placeholder="Përshkruaj shkurt çfarë ndodhi."
          />
          {cash && (
            <fieldset className="return-refund-account">
              <legend>Llogaria për rimbursim</legend>
              <p id={`return-refund-note-${orderId}`}>{cashRefundNote}</p>
              <label htmlFor={`return-iban-${orderId}`}>IBAN për rimbursim</label>
              <input
                ref={ibanRef}
                id={`return-iban-${orderId}`}
                value={iban}
                onChange={(event) => setIban(event.target.value)}
                required
                disabled={loading}
                maxLength={42}
                autoCapitalize="characters"
                autoComplete="off"
                spellCheck={false}
                placeholder="XK05 1212 0123 4567 8906"
                aria-invalid={accountProblem.includes("IBAN")}
                aria-describedby={`return-refund-note-${orderId}${accountProblem ? ` return-account-problem-${orderId}` : ""}`}
              />
              <label htmlFor={`return-holder-${orderId}`}>Emri i mbajtësit të llogarisë</label>
              <input
                id={`return-holder-${orderId}`}
                value={holder}
                onChange={(event) => setHolder(event.target.value)}
                required
                disabled={loading}
                maxLength={140}
                autoComplete="name"
                aria-invalid={Boolean(accountProblem) && !accountProblem.includes("IBAN")}
                aria-describedby={accountProblem ? `return-account-problem-${orderId}` : undefined}
              />
              {accountProblem && <p id={`return-account-problem-${orderId}`} className="form-error" role="alert">{accountProblem}</p>}
            </fieldset>
          )}
          {error && <p className="form-error" role="alert">{error}</p>}
          <button className="outline-button" type="submit" disabled={loading || !reason}>
            {loading ? "Po dërgohet…" : "Dërgo kërkesën"}
          </button>
        </form>
      )}
      <p className="return-policy">Çdo kërkesë shqyrtohet nga ekipi ynë. Miratimi i kthimit nuk është konfirmim rimbursimi.</p>
    </section>
  );
}
