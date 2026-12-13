"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { CheckCircle2, Copy, Wallet } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, Badge, EmptyState, Input, Label, Skeleton } from "@/components/ui/primitives";
import { formatPrice } from "../../format-price";
import { formatIban } from "../../iban";
import { orderNumber, paymentMethodLabel } from "../labels";
import { useRefreshCounts } from "../admin-shell";
import styles from "../panels.module.css";

type RefundDue = {
  orderId: string;
  status: string;
  amountMinor: number;
  currency: string;
  paymentMethod: string;
  providerState: string;
};
type ReturnAccount = { status: string; refundIban?: string; refundAccountHolder?: string; refundIbanLast4?: string };
type Account = { iban: string; holder: string } | "missing" | "loading";

function AccountBox({ account }: { account: Account }) {
  const [copied, setCopied] = useState(false);
  if (account === "loading") return <Skeleton className={styles.accountSkeleton} />;
  if (account === "missing") {
    return (
      <p className={styles.meta}>
        Kthimi nuk ka llogari bankare të ruajtur (ose u fshi pas 90 ditësh). Kontakto klientin para se ta paguash.
      </p>
    );
  }
  async function copy(iban: string) {
    try {
      await navigator.clipboard.writeText(iban);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2500);
    } catch {
      setCopied(false);
    }
  }
  return (
    <div className={styles.account}>
      <span className={styles.accountLabel}>Paguaj te</span>
      <span>{account.holder}</span>
      <div className={styles.copyRow}>
        <span className={styles.iban}>{formatIban(account.iban)}</span>
        <Button size="sm" variant="ghost" onClick={() => copy(account.iban)} aria-label="Kopjo IBAN-in">
          <Copy aria-hidden="true" /> {copied ? "U kopjua" : "Kopjo"}
        </Button>
      </div>
      <span role="status" className="sr-only">{copied ? "IBAN-i u kopjua" : ""}</span>
    </div>
  );
}

function RefundCard({ item, canOpenOrders, onDone }: { item: RefundDue; canOpenOrders: boolean; onDone: (item: RefundDue, message: string) => void }) {
  const card = item.paymentMethod === "RAIFFEISEN";
  const [reference, setReference] = useState("");
  const [account, setAccount] = useState<Account>(card ? "missing" : "loading");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const number = orderNumber(item.orderId);
  const referenceId = `refund-reference-${item.orderId}`;

  useEffect(() => {
    if (card) return;
    let current = true;
    fetch(`/api/admin/returns?orderId=${encodeURIComponent(item.orderId)}`, { cache: "no-store" })
      .then(async (response) => {
        const returns = response.ok ? await response.json() as ReturnAccount[] : [];
        const found = returns.find((row) => row.status === "RECEIVED" && row.refundIban);
        if (current) setAccount(found?.refundIban ? { iban: found.refundIban, holder: found.refundAccountHolder ?? "" } : "missing");
      })
      .catch(() => { if (current) setAccount("missing"); });
    return () => { current = false; };
  }, [card, item.orderId]);

  async function refund() {
    const trimmed = reference.trim();
    if (!card && !trimmed) {
      setError("Shkruaj referencën e transfertës bankare para se ta regjistrosh rimbursimin.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const response = await fetch(`/api/admin/payments/${encodeURIComponent(item.orderId)}/${card ? "refund" : "manual-refund"}`, {
        method: "POST",
        headers: { "content-type": "application/json", "idempotency-key": `refund-${item.orderId}-${item.amountMinor}` },
        body: JSON.stringify({ amountMinor: item.amountMinor, reason: "Kthim i pranuar", reference: trimmed }),
      });
      const body = await response.json().catch(() => ({})) as { error?: string };
      if (!response.ok) {
        setError(response.status === 403 ? "Roli yt nuk mund të rimbursojë." : body.error ?? "Rimbursimi nuk u krye.");
        return;
      }
      onDone(item, card ? `Rimbursimi i porosisë ${number} u dërgua te banka.` : `Rimbursimi i porosisë ${number} u regjistrua.`);
    } catch {
      setError("Rimbursimi nuk u krye. Kontrollo lidhjen dhe provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <li className={styles.card}>
      <div className={styles.main}>
        <div className={styles.titleLine}>
          {canOpenOrders
            ? <Link href={`/admin/orders/${encodeURIComponent(item.orderId)}`} className={styles.order}>{number}</Link>
            : <span className={styles.order}>{number}</span>}
          <Badge tone="brand">{paymentMethodLabel(item.paymentMethod)}</Badge>
        </div>
        <p className={styles.amount}>{formatPrice(item.amountMinor, item.currency)}</p>
        {!card && <AccountBox account={account} />}
      </div>
      <div className={styles.actions}>
        {!card && (
          <div className={styles.field}>
            <Label htmlFor={referenceId}>Referenca e transfertës</Label>
            <Input id={referenceId} value={reference} maxLength={120} autoComplete="off" required
              onChange={(event) => setReference(event.target.value)} />
            <p className={styles.hint}>Numri që jep banka pasi e dërgon transfertën.</p>
          </div>
        )}
        <div className={styles.buttons}>
          <Button size="sm" variant="primary" disabled={busy || (!card && !reference.trim())} onClick={refund}>
            {busy ? "Po ruhet…" : card ? "Rimburso në kartë" : "Regjistro rimbursimin"}
          </Button>
        </div>
        {error && <Alert tone="danger" role="alert">{error}</Alert>}
      </div>
    </li>
  );
}

/** Refunds due for received returns: card refunds through the bank, cash orders by transfer. */
export function RefundsPanel({ canOpenOrders }: { canOpenOrders: boolean }) {
  const [refunds, setRefunds] = useState<RefundDue[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [notice, setNotice] = useState("");
  const refreshCounts = useRefreshCounts();

  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/admin/payments/reconciliation", { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error("load");
        const body = await response.json() as { items?: RefundDue[] };
        setRefunds((body.items ?? []).filter((item) => item.providerState === "REFUND_REQUIRED" && item.status === "CAPTURED"));
      })
      .catch(() => { if (!controller.signal.aborted) setFailed(true); });
    return () => controller.abort();
  }, []);

  function done(item: RefundDue, message: string) {
    setRefunds((current) => current?.filter((entry) => entry.orderId !== item.orderId) ?? null);
    setNotice(message);
    refreshCounts();
  }

  return (
    <div className={styles.panel}>
      <p role="status" className={notice ? styles.notice : "sr-only"}>
        {notice && <CheckCircle2 aria-hidden="true" />}
        {notice}
      </p>
      {failed && <Alert tone="danger" role="alert">Rimbursimet nuk u ngarkuan. Rifresko faqen.</Alert>}
      {refunds === null && !failed ? (
        <div className={styles.list} aria-busy="true" aria-label="Po ngarkohen rimbursimet">
          <Skeleton className={styles.skeleton} />
        </div>
      ) : refunds && refunds.length === 0 ? (
        <EmptyState
          icon={<Wallet aria-hidden="true" />}
          title="Asnjë rimbursim në pritje"
          description="Kur magazina pranon mallin e kthyer, rimbursimi shfaqet këtu."
        />
      ) : refunds && (
        <ul className={styles.list}>
          {refunds.map((item) => <RefundCard key={item.orderId} item={item} canOpenOrders={canOpenOrders} onDone={done} />)}
        </ul>
      )}
    </div>
  );
}
