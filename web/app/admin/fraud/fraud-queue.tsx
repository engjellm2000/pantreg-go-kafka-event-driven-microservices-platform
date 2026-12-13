"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { AlertTriangle, CheckCircle2, ShieldCheck } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, Badge, EmptyState, Label, Skeleton, Textarea } from "@/components/ui/primitives";
import { formatPrice } from "../../format-price";
import { useRefreshCounts } from "../admin-shell";
import { formatWhen, fraudReasonLabel, orderNumber, waitingFor } from "../labels";
import styles from "./fraud.module.css";

type FraudCase = {
  orderId: string;
  totalMinor: number;
  currency: string;
  itemCount: number;
  score: number;
  reasonCodes: string[];
  createdAt: string;
};
type Decision = "ALLOW" | "DENY";

const hour = 60 * 60 * 1000;
const stockWarningHours = 20;

function CaseCard({ item, now, onDecided }: { item: FraudCase; now: number; onDecided: (item: FraudCase, decision: Decision | null, message: string) => void }) {
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState<Decision | null>(null);
  const [confirmDeny, setConfirmDeny] = useState(false);
  const [error, setError] = useState("");
  const confirmRef = useRef<HTMLDivElement>(null);
  const noteId = `note-${item.orderId}`;

  // The deny button is replaced by the question: read it out and keep focus there.
  useEffect(() => {
    if (confirmDeny) confirmRef.current?.focus();
  }, [confirmDeny]);
  const late = now - new Date(item.createdAt).getTime() >= stockWarningHours * hour;
  const trimmed = note.trim();

  async function decide(decision: Decision) {
    setBusy(decision);
    setError("");
    try {
      const response = await fetch(`/api/admin/fraud/cases/${encodeURIComponent(item.orderId)}/decision`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ decision, note: trimmed }),
      });
      if (response.status === 409) {
        onDecided(item, null, `Porosia ${orderNumber(item.orderId)} u vendos tashmë nga dikush tjetër.`);
        return;
      }
      if (!response.ok) {
        setError(response.status === 403 ? "Roli yt nuk mund të vendosë për këtë porosi." : "Vendimi nuk u ruajt. Provo përsëri.");
        return;
      }
      onDecided(item, decision, decision === "ALLOW"
        ? `Porosia ${orderNumber(item.orderId)} u lejua dhe vazhdon te pagesa ose dërgimi.`
        : `Porosia ${orderNumber(item.orderId)} u refuzua dhe u anulua.`);
    } catch {
      setError("Vendimi nuk u ruajt. Kontrollo lidhjen dhe provo përsëri.");
    } finally {
      setBusy(null);
    }
  }

  return (
    <li className={styles.case}>
      <div className={styles.caseHead}>
        <div>
          <Link href={`/admin/orders/${encodeURIComponent(item.orderId)}`} className={styles.orderLink}>
            {orderNumber(item.orderId)}
          </Link>
          <p className={styles.subtle}>
            Pret prej {waitingFor(item.createdAt, now)} · {formatWhen(item.createdAt)}
          </p>
        </div>
        <div className={styles.amount}>
          <strong>{formatPrice(item.totalMinor, item.currency)}</strong>
          <span className={styles.subtle}>{item.itemCount === 1 ? "1 artikull" : `${item.itemCount} artikuj`}</span>
        </div>
      </div>
      <div className={styles.badges}>
        <Badge tone={item.score >= 70 ? "danger" : "warning"}>Rreziku {item.score}/100</Badge>
        {late && (
          <Badge tone="danger">
            <AlertTriangle aria-hidden="true" className={styles.badgeIcon} /> Rezervimi i stokut skadon pas 24 orësh
          </Badge>
        )}
      </div>
      <ul className={styles.reasons} aria-label="Arsyet">
        {item.reasonCodes.map((code) => <li key={code}>{fraudReasonLabel(code)}</li>)}
      </ul>
      <div className={styles.decision}>
        <Label htmlFor={noteId}>Shënimi për vendimin</Label>
        <Textarea
          id={noteId}
          value={note}
          maxLength={500}
          rows={2}
          onChange={(event) => setNote(event.target.value)}
          placeholder="P.sh. Fola me klientin në telefon, porosia është e vërtetë."
          aria-describedby={`${noteId}-count`}
        />
        <p id={`${noteId}-count`} className={styles.subtle}>{note.length}/500 · i detyrueshëm</p>
        {error && <Alert tone="danger" role="alert">{error}</Alert>}
        {confirmDeny ? (
          <div ref={confirmRef} tabIndex={-1} className={styles.confirm} role="group" aria-label="Konfirmo refuzimin">
            <p>Porosia do të anulohet dhe klienti do të njoftohet. Vazhdo?</p>
            <div className={styles.actions}>
              <Button variant="danger" disabled={!trimmed || busy !== null} onClick={() => decide("DENY")}>
                {busy === "DENY" ? "Po refuzohet…" : "Po, refuzoje"}
              </Button>
              <Button variant="ghost" disabled={busy !== null} onClick={() => setConfirmDeny(false)}>Anulo</Button>
            </div>
          </div>
        ) : (
          <div className={styles.actions}>
            <Button variant="primary" disabled={!trimmed || busy !== null} onClick={() => decide("ALLOW")}>
              {busy === "ALLOW" ? "Po lejohet…" : "Lejo porosinë"}
            </Button>
            <Button variant="danger-outline" disabled={!trimmed || busy !== null} onClick={() => setConfirmDeny(true)}>
              Refuzo porosinë
            </Button>
          </div>
        )}
      </div>
    </li>
  );
}

/** Orders waiting for a person to allow or deny them, oldest first. */
export function FraudQueue() {
  const [cases, setCases] = useState<FraudCase[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [notice, setNotice] = useState("");
  const [now, setNow] = useState(0);
  const refreshCounts = useRefreshCounts();

  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/admin/fraud/cases", { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error("load");
        const body = await response.json() as { items?: FraudCase[] };
        setNow(Date.now());
        setCases(body.items ?? []);
      })
      .catch(() => { if (!controller.signal.aborted) setFailed(true); });
    const timer = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => { controller.abort(); window.clearInterval(timer); };
  }, []);

  function decided(item: FraudCase, _decision: Decision | null, message: string) {
    setCases((current) => current?.filter((other) => other.orderId !== item.orderId) ?? null);
    setNotice(message);
    refreshCounts();
  }

  if (failed) return <Alert tone="danger" role="alert" className={styles.top}>Rastet nuk u ngarkuan. Rifresko faqen.</Alert>;
  if (cases === null) {
    return (
      <div className={`${styles.top} ${styles.list}`} aria-busy="true" aria-label="Po ngarkohen rastet">
        <Skeleton className={styles.skeleton} />
        <Skeleton className={styles.skeleton} />
      </div>
    );
  }
  return (
    <div className={styles.top}>
      <p role="status" className={notice ? styles.notice : "sr-only"}>
        {notice && <CheckCircle2 aria-hidden="true" />}
        {notice}
      </p>
      {cases.length === 0 ? (
        <EmptyState
          icon={<ShieldCheck aria-hidden="true" />}
          title="Asnjë porosi në pritje"
          description="Kur sistemi ndal një porosi për kontroll, ajo shfaqet këtu dhe ti merr një email."
        />
      ) : (
        <ul className={styles.list}>
          {cases.map((item) => <CaseCard key={item.orderId} item={item} now={now} onDecided={decided} />)}
        </ul>
      )}
    </div>
  );
}
