"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { CheckCircle2, RotateCcw } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, Badge, EmptyState, Label, Skeleton, Textarea } from "@/components/ui/primitives";
import { maskIban } from "../../iban";
import { returnReasonLabel } from "../../return-requests";
import { formatWhen, orderNumber, returnStatusLabel, statusTone } from "../labels";
import { useRefreshCounts } from "../admin-shell";
import styles from "../panels.module.css";

type ReturnRequest = {
  id: string;
  orderId: string;
  reason: string;
  details?: string;
  status: string;
  decisionNote?: string;
  createdAt: string;
  decidedAt?: string;
  refundIbanLast4?: string;
  refundIban?: string;
  refundAccountHolder?: string;
};

const tabs = ["REQUESTED", "APPROVED", "RECEIVED", "REJECTED"];

function ReturnCard({ request, canReview, canReceive, canOpenOrders, onChanged }: {
  request: ReturnRequest;
  canReview: boolean;
  canReceive: boolean;
  canOpenOrders: boolean;
  onChanged: (updated: ReturnRequest, message: string) => void;
}) {
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const noteId = `return-note-${request.id}`;
  const reviewable = canReview && request.status === "REQUESTED";
  const receivable = canReceive && request.status === "APPROVED";

  async function send(path: string, method: string, body: unknown, done: string) {
    setBusy(true);
    setError("");
    try {
      const response = await fetch(path, { method, headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
      if (!response.ok) {
        setError(response.status === 409
          ? "Kërkesa ka ndryshuar ndërkohë. Rifresko listën."
          : response.status === 403 ? "Roli yt nuk mund ta bëjë këtë." : "Vendimi nuk u ruajt. Provo përsëri.");
        return;
      }
      onChanged({ ...request, ...(await response.json() as Partial<ReturnRequest>) }, done);
    } catch {
      setError("Vendimi nuk u ruajt. Kontrollo lidhjen dhe provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  const id = encodeURIComponent(request.id);
  const number = orderNumber(request.orderId);
  return (
    <li className={styles.card}>
      <div className={styles.main}>
        <div className={styles.titleLine}>
          {canOpenOrders
            ? <Link href={`/admin/orders/${encodeURIComponent(request.orderId)}`} className={styles.order}>{number}</Link>
            : <span className={styles.order}>{number}</span>}
          <Badge tone={statusTone(request.status)}>{returnStatusLabel(request.status)}</Badge>
        </div>
        <p className={styles.meta}><strong>{returnReasonLabel(request.reason)}</strong></p>
        {request.details && <p className={styles.quote}>{request.details}</p>}
        {request.decisionNote && <p className={styles.meta}>Shënimi i vendimit: {request.decisionNote}</p>}
        {(request.refundIbanLast4 || request.refundIban) && (
          <div className={styles.account}>
            <span className={styles.accountLabel}>Llogaria për rimbursim (porosi me para në dorë)</span>
            {request.refundAccountHolder && <span>{request.refundAccountHolder}</span>}
            <span className={styles.iban}>
              {request.refundIban ? maskIban(request.refundIban) : `•••• ${request.refundIbanLast4}`}
            </span>
          </div>
        )}
        <p className={styles.time}>Kërkuar {formatWhen(request.createdAt)}</p>
      </div>
      {(reviewable || receivable) && (
        <div className={styles.actions}>
          <Label htmlFor={noteId}>{reviewable ? "Shënim për klientin" : "Shënim (opsional)"}</Label>
          <Textarea id={noteId} value={note} maxLength={500} rows={2} onChange={(event) => setNote(event.target.value)}
            placeholder={reviewable ? "I detyrueshëm kur e refuzon" : "P.sh. kutia ishte e hapur"} />
          {reviewable ? (
            <div className={styles.buttons}>
              <Button size="sm" variant="primary" disabled={busy}
                onClick={() => send(`/api/admin/returns/${id}`, "PATCH", { status: "APPROVED", note: note.trim() }, `Kthimi i porosisë ${number} u aprovua.`)}>
                Aprovo kthimin
              </Button>
              <Button size="sm" variant="danger-outline" disabled={busy || !note.trim()}
                onClick={() => send(`/api/admin/returns/${id}`, "PATCH", { status: "REJECTED", note: note.trim() }, `Kthimi i porosisë ${number} u refuzua.`)}>
                Refuzo
              </Button>
            </div>
          ) : (
            <div className={styles.buttons}>
              <Button size="sm" variant="primary" disabled={busy}
                onClick={() => send(`/api/admin/returns/${id}/receive`, "POST", { restock: true, note: note.trim() }, `Malli i porosisë ${number} u pranua dhe u kthye në stok.`)}>
                Pranuar, në stok
              </Button>
              <Button size="sm" disabled={busy}
                onClick={() => send(`/api/admin/returns/${id}/receive`, "POST", { restock: false, note: note.trim() }, `Malli i porosisë ${number} u pranua si i dëmtuar.`)}>
                Pranuar, i dëmtuar
              </Button>
            </div>
          )}
          {error && <Alert tone="danger" role="alert">{error}</Alert>}
        </div>
      )}
    </li>
  );
}

/** Return requests by status, with the decisions the role may take. */
export function ReturnsPanel({ canReview, canReceive, canOpenOrders }: { canReview: boolean; canReceive: boolean; canOpenOrders: boolean }) {
  const pathname = usePathname();
  const params = useSearchParams();
  const status = tabs.includes(params.get("status") ?? "") ? params.get("status") as string : "REQUESTED";
  const orderId = params.get("orderId") ?? "";
  const [requests, setRequests] = useState<ReturnRequest[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [notice, setNotice] = useState("");
  const refreshCounts = useRefreshCounts();

  useEffect(() => {
    let current = true;
    queueMicrotask(() => { if (current) { setRequests(null); setFailed(false); } });
    const query = new URLSearchParams({ status });
    if (orderId) query.set("orderId", orderId);
    fetch(`/api/admin/returns?${query}`, { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("load");
        const body = await response.json() as ReturnRequest[];
        if (current) setRequests(body);
      })
      .catch(() => { if (current) setFailed(true); });
    return () => { current = false; };
  }, [status, orderId]);

  function tabHref(tab: string) {
    const query = new URLSearchParams({ status: tab });
    if (orderId) query.set("orderId", orderId);
    return `${pathname}?${query}`;
  }

  function changed(updated: ReturnRequest, message: string) {
    setRequests((current) => current?.filter((item) => item.id !== updated.id) ?? null);
    setNotice(updated.status === "RECEIVED" && message
      ? `${message} Rimbursimi shfaqet te Rimbursimet sapo pagesa të përditësohet.`
      : message);
    refreshCounts();
  }

  return (
    <div className={styles.panel}>
      <nav className={styles.tabs} aria-label="Gjendja e kthimeve">
        {tabs.map((tab) => (
          <Link key={tab} href={tabHref(tab)} scroll={false} className={styles.tab}
            aria-current={tab === status ? "page" : undefined} onClick={() => setNotice("")}>
            {returnStatusLabel(tab)}
          </Link>
        ))}
      </nav>
      {orderId && (
        <p className={styles.filter}>
          Vetëm porosia {orderNumber(orderId)} · <Link href={`${pathname}?status=${status}`}>Shiko të gjitha</Link>
        </p>
      )}
      <p role="status" className={notice ? styles.notice : "sr-only"}>
        {notice && <CheckCircle2 aria-hidden="true" />}
        {notice}
      </p>
      {failed && <Alert tone="danger" role="alert">Kthimet nuk u ngarkuan. Rifresko faqen.</Alert>}
      {requests === null && !failed ? (
        <div className={styles.list} aria-busy="true" aria-label="Po ngarkohen kthimet">
          <Skeleton className={styles.skeleton} />
          <Skeleton className={styles.skeleton} />
        </div>
      ) : requests && requests.length === 0 ? (
        <EmptyState
          icon={<RotateCcw aria-hidden="true" />}
          title="Asnjë kthim këtu"
          description={status === "REQUESTED" ? "Kur një klient kërkon kthim, kërkesa shfaqet këtu për shqyrtim." : "Zgjidh një gjendje tjetër më sipër."}
        />
      ) : requests && (
        <ul className={styles.list}>
          {requests.map((request) => (
            <ReturnCard key={request.id} request={request} canReview={canReview} canReceive={canReceive}
              canOpenOrders={canOpenOrders} onChanged={changed} />
          ))}
        </ul>
      )}
    </div>
  );
}
