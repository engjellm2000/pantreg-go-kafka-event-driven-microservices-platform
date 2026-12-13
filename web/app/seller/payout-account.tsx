"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { isValidIban, normalizeIban } from "../iban";
import styles from "./seller-payouts.module.css";

type Account = { maskedIban: string; accountHolder: string; updatedAt: string };

const dateFormat = new Intl.DateTimeFormat("sq-AL", { dateStyle: "medium" });

/** The bank account the shop's payouts go to: shown masked, changed by the owner. */
export function PayoutAccountCard() {
  const [account, setAccount] = useState<Account | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "owner-only" | "failed">("loading");
  const [editing, setEditing] = useState(false);
  const [iban, setIban] = useState("");
  const [holder, setHolder] = useState("");
  const [problem, setProblem] = useState("");
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState("");
  const ibanRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    fetch("/api/seller/payout-account", { cache: "no-store" })
      .then(async (response) => {
        if (response.status === 404) return setState("ready");
        if (response.status === 403) return setState("owner-only");
        if (!response.ok) throw new Error("load");
        setAccount(await response.json() as Account);
        setState("ready");
      })
      .catch(() => setState("failed"));
  }, []);

  useEffect(() => {
    if (editing) ibanRef.current?.focus();
  }, [editing]);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const normalized = normalizeIban(iban);
    if (!isValidIban(normalized)) {
      setProblem("Kontrollo IBAN-in: fillon me kodin e shtetit (p.sh. XK05) dhe ka të gjitha shifrat e llogarisë.");
      ibanRef.current?.focus();
      return;
    }
    if (holder.trim().length < 2) {
      setProblem("Shkruaj emrin e mbajtësit të llogarisë, siç e ka banka.");
      return;
    }
    setSaving(true);
    setProblem("");
    try {
      const response = await fetch("/api/seller/payout-account", {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ iban: normalized, accountHolder: holder.trim() }),
      });
      if (!response.ok) {
        setProblem(response.status === 403
          ? "Vetëm pronari i dyqanit mund ta ndryshojë llogarinë, dhe jo kur dyqani është i pezulluar."
          : "Llogaria nuk u ruajt. Provo përsëri.");
        return;
      }
      setAccount(await response.json() as Account);
      setEditing(false);
      setIban("");
      setHolder("");
      setNotice("Llogaria u ruajt. Të dërguam një email për ta konfirmuar ndryshimin.");
    } catch {
      setProblem("Llogaria nuk u ruajt. Kontrollo lidhjen dhe provo përsëri.");
    } finally {
      setSaving(false);
    }
  }

  if (state === "loading") return <div className={styles.card} aria-busy="true"><p className="seller-note">Po ngarkohet llogaria…</p></div>;
  if (state === "owner-only") return null;

  return (
    <div className={styles.card}>
      <div className={styles.cardHead}>
        <h3 className={styles.cardTitle}>Llogaria për pagesa</h3>
        {account && !editing && (
          <button type="button" className="button button-secondary" onClick={() => { setNotice(""); setEditing(true); }}>Ndrysho</button>
        )}
      </div>
      {state === "failed" && <p className="form-error" role="alert">Llogaria nuk u ngarkua. Rifresko faqen.</p>}
      {notice && <p className="seller-submit-status" role="status">{notice}</p>}
      {account && !editing && (
        <dl className={styles.account}>
          <div><dt>IBAN</dt><dd className={styles.mono}>{account.maskedIban}</dd></div>
          <div><dt>Mbajtësi</dt><dd>{account.accountHolder}</dd></div>
          <div><dt>Ndryshuar</dt><dd>{dateFormat.format(new Date(account.updatedAt))}</dd></div>
        </dl>
      )}
      {!account && !editing && state === "ready" && (
        <div className={styles.missing}>
          <p>Shto llogarinë bankare ku do të dërgojmë fitimet e dyqanit. Pa të nuk mund të të paguajmë.</p>
          <button type="button" className="button" onClick={() => setEditing(true)}>Shto llogarinë</button>
        </div>
      )}
      {editing && (
        <form className={styles.form} onSubmit={save} aria-busy={saving}>
          <label htmlFor="payout-iban">IBAN
            <input ref={ibanRef} id="payout-iban" value={iban} required maxLength={42} autoComplete="off" autoCapitalize="characters"
              spellCheck={false} placeholder="XK05 1212 0123 4567 8906" disabled={saving}
              aria-invalid={problem.includes("IBAN")} aria-describedby={problem ? "payout-problem" : undefined}
              onChange={(event) => setIban(event.target.value)} />
          </label>
          <label htmlFor="payout-holder">Emri i mbajtësit të llogarisë
            <input id="payout-holder" value={holder} required maxLength={140} autoComplete="organization" disabled={saving}
              onChange={(event) => setHolder(event.target.value)} />
          </label>
          <small className="seller-profile-help">Për siguri, IBAN-i i ruajtur nuk shfaqet i plotë. Shkruaje përsëri të gjithë kur e ndryshon.</small>
          {problem && <p id="payout-problem" className="form-error" role="alert">{problem}</p>}
          <div className={styles.buttons}>
            <button type="submit" className="button" disabled={saving}>{saving ? "Po ruhet…" : "Ruaj llogarinë"}</button>
            <button type="button" className="button button-secondary" disabled={saving} onClick={() => { setEditing(false); setProblem(""); }}>Anulo</button>
          </div>
        </form>
      )}
    </div>
  );
}
