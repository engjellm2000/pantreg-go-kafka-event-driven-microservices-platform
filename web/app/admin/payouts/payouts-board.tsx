"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { AlertTriangle, CheckCircle2, Wallet } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, Badge, EmptyState, Input, Label, Skeleton } from "@/components/ui/primitives";
import { Sheet } from "@/components/ui/sheet";
import { formatPrice } from "../../format-price";
import { formatIban, maskIban } from "../../iban";
import { formatWhen, payoutStatusLabel, statusTone } from "../labels";
import { amountInput, byAmountOwed, parseAmountMinor } from "../money";
import { useRefreshCounts } from "../admin-shell";
import styles from "./payouts.module.css";

type Balance = { sellerId: string; availableMinor: number; pendingMinor: number; currency: string };
type Seller = { id: string; storeName: string; legalName: string; status: string; payoutAccount: { iban: string; accountHolder: string } | null };
type Payout = {
  id: string;
  sellerId: string;
  amountMinor: number;
  currency: string;
  status: string;
  bankReference?: string;
  note?: string;
  createdAt: string;
  paidAt?: string;
  updatedAt: string;
};
type Data = { balances: Balance[]; sellers: Map<string, Seller>; payouts: Payout[] };

async function json<T>(path: string): Promise<T> {
  const response = await fetch(path, { cache: "no-store" });
  if (!response.ok) throw new Error(String(response.status));
  return response.json() as Promise<T>;
}

async function loadData(): Promise<Data> {
  const [balances, sellers, payouts] = await Promise.all([
    json<{ items: Balance[] }>("/api/admin/settlements/balances"),
    json<Seller[]>("/api/admin/sellers"),
    json<{ items: Payout[] }>("/api/admin/payouts"),
  ]);
  return {
    balances: balances.items,
    sellers: new Map(sellers.map((seller) => [seller.id, seller])),
    payouts: payouts.items,
  };
}

function shopName(sellers: Map<string, Seller>, id: string) {
  return sellers.get(id)?.storeName ?? `Dyqan ${id.slice(0, 8)}`;
}

function errorMessage(status: number, body: { error?: string }) {
  if (status === 403) return "Roli yt nuk mund t'i menaxhojë pagesat.";
  if (body.error === "insufficient available balance") return "Shuma është më e madhe se balanca e disponueshme.";
  if (body.error === "payout is not open") return "Kjo pagesë është mbyllur ndërkohë. Rifresko faqen.";
  if (body.error === "idempotency key reused with a different request") return "Kjo dritare u përdor për një pagesë tjetër. Mbylle dhe hape përsëri.";
  return "Veprimi nuk u ruajt. Provo përsëri.";
}

async function post(path: string, body: unknown, headers: Record<string, string> = {}) {
  const response = await fetch(path, {
    method: "POST",
    headers: { "content-type": "application/json", ...headers },
    body: JSON.stringify(body),
  });
  const parsed = await response.json().catch(() => ({})) as { error?: string };
  return { ok: response.ok, status: response.status, body: parsed };
}

function CreatePayout({ balance, seller, onClose, onCreated }: {
  balance: Balance;
  seller: Seller | undefined;
  onClose: () => void;
  onCreated: (message: string) => void;
}) {
  // One key per opening of this dialog: a retry or a double click sends the
  // same key, so the payout is created once.
  const [key] = useState(() => crypto.randomUUID());
  const [amount, setAmount] = useState(amountInput(balance.availableMinor));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const minor = parseAmountMinor(amount);
  const tooMuch = minor !== null && minor > balance.availableMinor;
  const name = seller?.storeName ?? balance.sellerId;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (minor === null || tooMuch || busy) return;
    setBusy(true);
    setError("");
    try {
      const result = await post("/api/admin/payouts", { sellerId: balance.sellerId, amountMinor: minor, currency: balance.currency },
        { "idempotency-key": key });
      if (!result.ok) {
        setError(errorMessage(result.status, result.body));
        return;
      }
      onCreated(`Pagesa prej ${formatPrice(minor, balance.currency)} për ${name} u krijua. Bëj transfertën dhe shënoje si të paguar.`);
    } catch {
      setError("Lidhja dështoi. Provo përsëri: pagesa nuk do të krijohet dy herë.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet open onOpenChange={(open) => { if (!open && !busy) onClose(); }} title={`Pagesë për ${name}`}
      description={`E disponueshme: ${formatPrice(balance.availableMinor, balance.currency)}`}>
      <form className={styles.form} onSubmit={submit}>
        {seller?.payoutAccount && (
          <div className={styles.account}>
            <span className={styles.accountLabel}>Transferta shkon te</span>
            <span>{seller.payoutAccount.accountHolder}</span>
            <span className={styles.iban}>{formatIban(seller.payoutAccount.iban)}</span>
          </div>
        )}
        <div className={styles.field}>
          <Label htmlFor="payout-amount">Shuma (€)</Label>
          <Input id="payout-amount" inputMode="decimal" autoComplete="off" value={amount} required
            aria-invalid={minor === null || tooMuch} aria-describedby="payout-amount-hint"
            onChange={(event) => setAmount(event.target.value)} />
          <p id="payout-amount-hint" className={tooMuch || (amount && minor === null) ? styles.fieldError : styles.hint}>
            {tooMuch ? "Më shumë se balanca e disponueshme." : amount && minor === null ? "Shkruaj një shumë si 125,50." : "Mund të paguash më pak se e gjithë balanca."}
          </p>
        </div>
        {error && <Alert tone="danger" role="alert">{error}</Alert>}
        <div className={styles.buttons}>
          <Button type="submit" variant="primary" disabled={busy || minor === null || tooMuch}>
            {busy ? "Po krijohet…" : "Krijo pagesën"}
          </Button>
          <Button type="button" variant="ghost" disabled={busy} onClick={onClose}>Anulo</Button>
        </div>
      </form>
    </Sheet>
  );
}

function OpenPayout({ payout, name, onClosed }: { payout: Payout; name: string; onClosed: (message: string) => void }) {
  const [mode, setMode] = useState<"" | "paid" | "cancel">("");
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const trimmed = text.trim();

  // The buttons that opened the form are gone: keyboard focus moves into it.
  useEffect(() => {
    if (mode) inputRef.current?.focus();
  }, [mode]);

  const valid = mode === "paid" ? trimmed.length >= 3 && trimmed.length <= 64 : trimmed.length >= 3 && trimmed.length <= 500;
  const inputId = `payout-${mode}-${payout.id}`;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!valid || busy) return;
    setBusy(true);
    setError("");
    try {
      const id = encodeURIComponent(payout.id);
      const result = mode === "paid"
        ? await post(`/api/admin/payouts/${id}/paid`, { bankReference: trimmed })
        : await post(`/api/admin/payouts/${id}/cancel`, { reason: trimmed });
      if (!result.ok) {
        setError(errorMessage(result.status, result.body));
        return;
      }
      onClosed(mode === "paid"
        ? `Pagesa për ${name} u shënua si e paguar.`
        : `Pagesa për ${name} u anulua dhe shuma u kthye te balanca e dyqanit.`);
    } catch {
      setError("Lidhja dështoi. Provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <li className={styles.payout}>
      <div className={styles.payoutMain}>
        <strong>{name}</strong>
        <span className={styles.amount}>{formatPrice(payout.amountMinor, payout.currency)}</span>
        <span className={styles.subtle}>Krijuar {formatWhen(payout.createdAt)}</span>
      </div>
      {mode === "" ? (
        <div className={styles.buttons}>
          <Button size="sm" variant="primary" onClick={() => { setMode("paid"); setText(""); }}>Shëno si të paguar</Button>
          <Button size="sm" variant="ghost" onClick={() => { setMode("cancel"); setText(""); }}>Anulo</Button>
        </div>
      ) : (
        <form className={styles.inlineForm} onSubmit={submit}>
          <div className={styles.field}>
            <Label htmlFor={inputId}>{mode === "paid" ? "Referenca e transfertës nga banka" : "Arsyeja e anulimit"}</Label>
            <Input ref={inputRef} id={inputId} value={text} autoComplete="off" maxLength={mode === "paid" ? 64 : 500} required
              onChange={(event) => setText(event.target.value)} />
          </div>
          <div className={styles.buttons}>
            <Button type="submit" size="sm" variant={mode === "paid" ? "primary" : "danger"} disabled={!valid || busy}>
              {busy ? "Po ruhet…" : mode === "paid" ? "Ruaj" : "Anulo pagesën"}
            </Button>
            <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => setMode("")}>Kthehu</Button>
          </div>
          {error && <Alert tone="danger" role="alert">{error}</Alert>}
        </form>
      )}
    </li>
  );
}

/** What each shop is owed, payouts waiting for a transfer, and their history. */
export function PayoutsBoard() {
  const [data, setData] = useState<Data | null>(null);
  const [failed, setFailed] = useState(false);
  const [notice, setNotice] = useState("");
  const [creating, setCreating] = useState<Balance | null>(null);
  const refreshCounts = useRefreshCounts();

  const refresh = useCallback(() => {
    loadData().then(setData).catch(() => setFailed(true));
  }, []);
  useEffect(refresh, [refresh]);

  function done(message: string) {
    setCreating(null);
    setNotice(message);
    refresh();
    refreshCounts();
  }

  if (failed) return <Alert tone="danger" role="alert" className={styles.top}>Pagesat nuk u ngarkuan. Rifresko faqen.</Alert>;
  if (!data) {
    return (
      <div className={styles.top} aria-busy="true" aria-label="Po ngarkohen pagesat">
        <Skeleton className={styles.skeleton} />
      </div>
    );
  }
  const open = data.payouts.filter((payout) => payout.status === "CREATED");
  const history = data.payouts.filter((payout) => payout.status !== "CREATED");
  const owed = data.balances.filter((balance) => balance.availableMinor > 0 || balance.pendingMinor > 0).sort(byAmountOwed);

  return (
    <div className={styles.top}>
      <p role="status" className={notice ? styles.notice : "sr-only"}>
        {notice && <CheckCircle2 aria-hidden="true" />}
        {notice}
      </p>

      <section aria-labelledby="balances-heading" className={styles.section}>
        <h2 id="balances-heading" className={styles.heading}>Balancat e dyqaneve</h2>
        {owed.length === 0 ? (
          <EmptyState icon={<Wallet aria-hidden="true" />} title="Asnjë balancë"
            description="Kur dyqanet shesin, fitimet e tyre shfaqen këtu pas periudhës së mbajtjes." />
        ) : (
          <div className={styles.tableWrap}>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th scope="col">Dyqani</th>
                  <th scope="col" className={styles.number}>E disponueshme</th>
                  <th scope="col" className={styles.number}>Në pritje</th>
                  <th scope="col">Llogaria</th>
                  <th scope="col"><span className="sr-only">Veprime</span></th>
                </tr>
              </thead>
              <tbody>
                {owed.map((balance) => {
                  const seller = data.sellers.get(balance.sellerId);
                  return (
                    <tr key={`${balance.sellerId}-${balance.currency}`}>
                      <th scope="row">
                        {shopName(data.sellers, balance.sellerId)}
                        {seller && seller.status !== "APPROVED" && <Badge tone="warning" className={styles.inlineBadge}>{seller.status === "SUSPENDED" ? "I pezulluar" : "Pa miratim"}</Badge>}
                      </th>
                      <td className={styles.number}>{formatPrice(balance.availableMinor, balance.currency)}</td>
                      <td className={`${styles.number} ${styles.subtle}`}>{formatPrice(balance.pendingMinor, balance.currency)}</td>
                      <td>
                        {seller?.payoutAccount ? (
                          <span className={styles.iban}>{maskIban(seller.payoutAccount.iban)}</span>
                        ) : (
                          <span className={styles.warning}><AlertTriangle aria-hidden="true" /> Pa llogari bankare</span>
                        )}
                      </td>
                      <td className={styles.actionCell}>
                        <Button size="sm" variant="primary" disabled={balance.availableMinor <= 0 || !seller?.payoutAccount}
                          onClick={() => { setNotice(""); setCreating(balance); }}>
                          Krijo pagesën
                        </Button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section aria-labelledby="open-heading" className={styles.section}>
        <h2 id="open-heading" className={styles.heading}>Presin transfertën {open.length > 0 && <Badge tone="warning">{open.length}</Badge>}</h2>
        {open.length === 0 ? (
          <p className={styles.subtle}>Asnjë pagesë e hapur.</p>
        ) : (
          <ul className={styles.list}>
            {open.map((payout) => (
              <OpenPayout key={payout.id} payout={payout} name={shopName(data.sellers, payout.sellerId)} onClosed={done} />
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="history-heading" className={styles.section}>
        <h2 id="history-heading" className={styles.heading}>Historiku</h2>
        {history.length === 0 ? (
          <p className={styles.subtle}>Ende asnjë pagesë e mbyllur.</p>
        ) : (
          <div className={styles.tableWrap}>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th scope="col">Dyqani</th>
                  <th scope="col" className={styles.number}>Shuma</th>
                  <th scope="col">Gjendja</th>
                  <th scope="col">Referenca ose arsyeja</th>
                  <th scope="col">Data</th>
                </tr>
              </thead>
              <tbody>
                {history.map((payout) => (
                  <tr key={payout.id}>
                    <th scope="row">{shopName(data.sellers, payout.sellerId)}</th>
                    <td className={styles.number}>{formatPrice(payout.amountMinor, payout.currency)}</td>
                    <td><Badge tone={statusTone(payout.status)}>{payoutStatusLabel(payout.status)}</Badge></td>
                    <td className={styles.reference}>{payout.status === "PAID" ? payout.bankReference : payout.note}</td>
                    <td className={styles.subtle}>{formatWhen(payout.paidAt ?? payout.updatedAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {creating && (
        <CreatePayout balance={creating} seller={data.sellers.get(creating.sellerId)}
          onClose={() => setCreating(null)} onCreated={done} />
      )}
    </div>
  );
}
