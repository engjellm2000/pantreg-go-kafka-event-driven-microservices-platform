"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { PageHeader, Skeleton, Stat } from "@/components/ui/primitives";
import { Coupons, UserRoles } from "./admin-tools";
import { ListingReview } from "./listing-review";
import { ReviewModeration } from "./review-moderation";
import styles from "./page.module.css";

type Seller = { id: string; legalName: string; storeName: string; status: string };
type ReturnRequest = {
  id: string;
  orderId: string;
  customerId: string;
  reason: string;
  details?: string;
  status: "REQUESTED" | "APPROVED" | "REJECTED" | "RECEIVED";
  decisionNote?: string;
};

type RefundDue = {
  orderId: string;
  status: string;
  amountMinor: number;
  currency: string;
  paymentMethod: string;
  providerState: string;
};

function formatMinor(amountMinor: number, currency: string) {
  return new Intl.NumberFormat("sq-AL", { style: "currency", currency }).format(amountMinor / 100);
}

export default function AdminPage() {
  const [sellers, setSellers] = useState<Seller[]>([]);
  const [returns, setReturns] = useState<ReturnRequest[]>([]);
  const [reviewNotes, setReviewNotes] = useState<Record<string, string>>({});
  const [reviewing, setReviewing] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [refunds, setRefunds] = useState<RefundDue[]>([]);
  const [payoutReferences, setPayoutReferences] = useState<Record<string, string>>({});
  const [refunding, setRefunding] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    Promise.all([
      fetch("/api/admin/sellers", { cache: "no-store" }),
      fetch("/api/admin/returns", { cache: "no-store" }),
    ])
      .then(async ([sellerResponse, returnResponse]) => {
        if (!sellerResponse.ok || !returnResponse.ok) {
          const response = !sellerResponse.ok ? sellerResponse : returnResponse;
          throw new Error(response.status === 403 ? "Nuk ke të drejta administratori." : "Të dhënat e administrimit nuk u ngarkuan.");
        }
        setSellers(await sellerResponse.json());
        setReturns(await returnResponse.json());
        const reconciliation = await fetch("/api/admin/payments/reconciliation", { cache: "no-store" });
        if (reconciliation.ok) {
          const body = await reconciliation.json() as { items?: RefundDue[] };
          setRefunds((body.items ?? []).filter((item) => item.providerState === "REFUND_REQUIRED" && item.status === "CAPTURED"));
        }
      })
      .catch((cause) => setError(cause instanceof Error ? cause.message : "Gabim administrimi"))
      .finally(() => setLoading(false));
  }, []);

  async function moderate(id: string, action: "approve" | "suspend") {
    setError("");
    try {
      const gateway = `/api/admin/sellers/${encodeURIComponent(id)}/${action}`;
      const response = await fetch(gateway, { method: "POST" });
      if (!response.ok) {
        setError(response.status === 403
          ? "Nuk ke të drejta administratori për këtë veprim."
          : "Vendimi për shitësin nuk u ruajt. Provo përsëri.");
        return;
      }
      setSellers((current) => current.map((seller) => seller.id === id ? { ...seller, status: action === "approve" ? "APPROVED" : "SUSPENDED" } : seller));
    } catch {
      setError("Lidhja dështoi. Vendimi për shitësin nuk u ruajt.");
    }
  }

  async function reviewReturn(request: ReturnRequest, status: "APPROVED" | "REJECTED") {
    setReviewing(request.id);
    setError("");
    try {
      const response = await fetch(`/api/admin/returns/${encodeURIComponent(request.id)}`, {
        method: "PATCH",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ status, note: reviewNotes[request.id] ?? "" }),
      });
      if (!response.ok) {
        setError(response.status === 409
          ? "Kërkesa u shqyrtua tashmë. Rifresko faqen për gjendjen aktuale."
          : response.status === 403
            ? "Nuk ke të drejta administratori për këtë veprim."
            : "Vendimi nuk u ruajt. Provo përsëri.");
        return;
      }
      const updated = await response.json() as ReturnRequest;
      setReturns((current) => current.map((item) => item.id === updated.id ? updated : item));
    } catch {
      setError("Lidhja dështoi. Vendimi nuk u ruajt.");
    } finally {
      setReviewing("");
    }
  }

  async function receiveReturn(request: ReturnRequest, restock: boolean) {
    setReviewing(request.id);
    setError("");
    try {
      const response = await fetch(`/api/admin/returns/${encodeURIComponent(request.id)}/receive`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ restock, note: reviewNotes[request.id] ?? "" }),
      });
      if (!response.ok) {
        setError(response.status === 409 ? "Vetëm kthimet e miratuara mund të pranohen." : "Pranimi i kthimit nuk u ruajt.");
        return;
      }
      const updated = await response.json() as ReturnRequest;
      setReturns((current) => current.map((item) => item.id === updated.id ? updated : item));
      setNotice("Kthimi u pranua. Rimbursimi shfaqet te lista e rimbursimeve sapo pagesa të përditësohet.");
    } catch {
      setError("Lidhja dështoi. Pranimi i kthimit nuk u ruajt.");
    } finally {
      setReviewing("");
    }
  }

  async function refund(item: RefundDue) {
    const card = item.paymentMethod === "RAIFFEISEN";
    const reference = (payoutReferences[item.orderId] ?? "").trim();
    if (!card && !reference) {
      setError("Shkruaj referencën e pagesës (p.sh. numri i transfertës bankare) para se ta regjistrosh rimbursimin.");
      return;
    }
    setRefunding(item.orderId);
    setError("");
    try {
      const response = await fetch(`/api/admin/payments/${encodeURIComponent(item.orderId)}/${card ? "refund" : "manual-refund"}`, {
        method: "POST",
        headers: { "content-type": "application/json", "idempotency-key": `refund-${item.orderId}-${item.amountMinor}` },
        body: JSON.stringify({ amountMinor: item.amountMinor, reason: "Kthim i pranuar", reference }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) {
        setError(body.error ?? "Rimbursimi nuk u krye.");
        return;
      }
      setRefunds((current) => current.filter((entry) => entry.orderId !== item.orderId));
      setNotice(card ? "Rimbursimi u dërgua te banka." : "Rimbursimi u regjistrua.");
    } catch {
      setError("Lidhja dështoi. Rimbursimi nuk u krye.");
    } finally {
      setRefunding("");
    }
  }

  const pendingReturns = returns.filter((request) => request.status === "REQUESTED").length;
  const pendingSellers = sellers.filter((seller) => seller.status === "PENDING").length;

  return <main className="account-page">
    <section className={`${styles.shell} admin-shell`}>
      <PageHeader
        eyebrow="Pantreg · Administrimi"
        title="Paneli i administratorit"
        description="Rimbursimet, kthimet, shitësit, kuponët dhe rolet e stafit në një vend."
        actions={<Link className="outline-button" href="/admin/landing">Redakto faqen kryesore</Link>}
      />
      {error && <p className="form-error" role="alert">{error}</p>}
      {notice && <p className="seller-submit-status" role="status">{notice}</p>}
      {loading ? <div className={styles.stats}><Skeleton className={styles.statSkeleton} /><Skeleton className={styles.statSkeleton} /><Skeleton className={styles.statSkeleton} /></div> : <>
        <div className={styles.stats}>
          <Stat label="Rimbursime në pritje" value={refunds.length} />
          <Stat label="Kthime për shqyrtim" value={pendingReturns} hint={`${returns.length} gjithsej`} />
          <Stat label="Shitës në pritje" value={pendingSellers} hint={`${sellers.length} gjithsej`} />
        </div>
        <section className="admin-panel">
        <h2 className="admin-section-heading">Rimbursime në pritje</h2>
        {refunds.length ? <div className="invoice-list">{refunds.map((item) => <article className="invoice-card" key={item.orderId}>
          <div>
            <span className="invoice-status">{item.paymentMethod}</span>
            <h3>Porosia #{item.orderId.slice(0, 8).toUpperCase()}</h3>
            <p>{formatMinor(item.amountMinor, item.currency)}</p>
          </div>
          <div className="return-review-actions">
            {item.paymentMethod !== "RAIFFEISEN" && <>
              <label htmlFor={`payout-${item.orderId}`}>Referenca e pagesës te klienti</label>
              <input id={`payout-${item.orderId}`} maxLength={120} value={payoutReferences[item.orderId] ?? ""}
                onChange={(event) => setPayoutReferences((current) => ({ ...current, [item.orderId]: event.target.value }))} />
            </>}
            <button className="outline-button" disabled={refunding === item.orderId} onClick={() => void refund(item)}>
              {item.paymentMethod === "RAIFFEISEN" ? "Rimburso në kartë" : "Regjistro rimbursimin"}
            </button>
          </div>
        </article>)}</div> : <p className="detail-empty">Nuk ka rimbursime në pritje.</p>}
        </section>

        <section className="admin-panel">
        <h2 className="admin-section-heading">Kërkesat për kthim</h2>
        {returns.length ? <div className="invoice-list">{returns.map((request) => <article className="invoice-card" key={request.id}>
          <div>
            <span className={`invoice-status ${request.status.toLowerCase()}`}>{request.status}</span>
            <h3>Porosia #{request.orderId.slice(0, 8).toUpperCase()}</h3>
            <p>{request.reason} · Klienti {request.customerId}</p>
            {request.details && <p>{request.details}</p>}
            {request.decisionNote && <p className="return-decision-note">Shënimi i vendimit: {request.decisionNote}</p>}
          </div>
          {request.status === "REQUESTED" && <div className="return-review-actions">
            <label htmlFor={`review-note-${request.id}`}>Shënim për klientin</label>
            <textarea
              id={`review-note-${request.id}`}
              value={reviewNotes[request.id] ?? ""}
              maxLength={500}
              rows={2}
              onChange={(event) => setReviewNotes((current) => ({ ...current, [request.id]: event.target.value }))}
            />
            <div className="order-actions">
              <button className="outline-button" disabled={reviewing === request.id} onClick={() => void reviewReturn(request, "APPROVED")}>Mirato kthimin</button>
              <button className="text-button" disabled={reviewing === request.id || !(reviewNotes[request.id] ?? "").trim()} onClick={() => void reviewReturn(request, "REJECTED")}>Refuzo</button>
            </div>
          </div>}
          {request.status === "APPROVED" && <div className="order-actions">
            <button className="outline-button" disabled={reviewing === request.id} onClick={() => void receiveReturn(request, true)}>Pranuar — rikthe në stok</button>
            <button className="text-button" disabled={reviewing === request.id} onClick={() => void receiveReturn(request, false)}>Pranuar — e dëmtuar</button>
          </div>}
        </article>)}</div> : <p className="detail-empty">Nuk ka kërkesa për kthim.</p>}
        </section>

        <section className="admin-panel">
        <h2 className="admin-section-heading">Aplikimet e shitësve</h2>
        <div className="invoice-list">{sellers.map((seller) => <article className="invoice-card" key={seller.id}>
        <div><span className="invoice-status">{seller.status}</span><h3>{seller.storeName}</h3><p>{seller.legalName}</p></div>
        <div className="invoice-actions">
          {seller.status !== "APPROVED" && <button className="outline-button" onClick={() => moderate(seller.id, "approve")}>Mirato</button>}
          {seller.status !== "SUSPENDED" && <button className="text-button" onClick={() => moderate(seller.id, "suspend")}>Pezullo</button>}
        </div>
      </article>)}</div>
        {!sellers.length && <p className="detail-empty">Nuk ka aplikime nga shitësit.</p>}
        </section>

        <section className="admin-panel"><ListingReview /></section>
        <section className="admin-panel"><ReviewModeration /></section>
        <section className="admin-panel"><Coupons /></section>
        <section className="admin-panel"><UserRoles /></section>
      </>}
    </section>
  </main>;
}
