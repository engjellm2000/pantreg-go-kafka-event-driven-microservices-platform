"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { AlertTriangle, CheckCircle2, ChevronDown, Store } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, Badge, EmptyState, Skeleton } from "@/components/ui/primitives";
import { maskIban } from "../../iban";
import { formatDay, formatWhen, sellerStatusLabel, statusTone } from "../labels";
import { useRefreshCounts } from "../admin-shell";
import styles from "../panels.module.css";

type Seller = {
  id: string;
  legalName: string;
  storeName: string;
  status: string;
  taxNumber: string;
  businessAddress: string;
  contactEmail: string;
  termsVersion?: string;
  termsAcceptedAt: string | null;
  payoutAccount: { iban: string; accountHolder: string; updatedAt: string } | null;
  createdAt: string;
  approvedAt?: string;
};
type Action = "approve" | "suspend" | "reinstate";

const tabs = ["PENDING", "APPROVED", "SUSPENDED"];
const tabLabels: Record<string, string> = { PENDING: "Në pritje", APPROVED: "Të miratuar", SUSPENDED: "Të pezulluar" };
const results: Record<Action, { status: string; message: (name: string) => string }> = {
  approve: { status: "APPROVED", message: (name) => `${name} u miratua dhe mund të fillojë të shesë.` },
  suspend: { status: "SUSPENDED", message: (name) => `${name} u pezullua. Produktet e tij u hoqën nga faqja.` },
  reinstate: { status: "APPROVED", message: (name) => `${name} u rikthye. Produktet e tij shfaqen përsëri.` },
};

function SellerRow({ seller, onChanged }: { seller: Seller; onChanged: (seller: Seller, message: string) => void }) {
  const [open, setOpen] = useState(false);
  const [confirmSuspend, setConfirmSuspend] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const confirmRef = useRef<HTMLDivElement>(null);
  const detailsId = `seller-details-${seller.id}`;

  // The suspend button is replaced by the question: read it out and keep focus there.
  useEffect(() => {
    if (confirmSuspend) confirmRef.current?.focus();
  }, [confirmSuspend]);

  async function act(action: Action) {
    setBusy(true);
    setError("");
    try {
      const response = await fetch(`/api/admin/sellers/${encodeURIComponent(seller.id)}/${action}`, { method: "POST" });
      if (!response.ok) {
        setError(response.status === 404
          ? "Gjendja e dyqanit ka ndryshuar ndërkohë. Rifresko faqen."
          : response.status === 403 ? "Roli yt nuk mund ta bëjë këtë." : "Vendimi nuk u ruajt. Provo përsëri.");
        return;
      }
      const result = results[action];
      onChanged({ ...seller, status: result.status }, result.message(seller.storeName));
    } catch {
      setError("Vendimi nuk u ruajt. Kontrollo lidhjen dhe provo përsëri.");
    } finally {
      setBusy(false);
      setConfirmSuspend(false);
    }
  }

  return (
    <li className={styles.card}>
      <div className={styles.main}>
        <div className={styles.titleLine}>
          <strong>{seller.storeName}</strong>
          <Badge tone={statusTone(seller.status)}>{sellerStatusLabel(seller.status)}</Badge>
          {!seller.payoutAccount && seller.status === "APPROVED" && <Badge tone="warning">Pa llogari bankare</Badge>}
        </div>
        <p className={styles.meta}>{seller.legalName} · aplikoi më {formatDay(seller.createdAt)}</p>
        <button type="button" className={styles.disclosure} aria-expanded={open} aria-controls={detailsId} onClick={() => setOpen(!open)}>
          <ChevronDown aria-hidden="true" /> {open ? "Fshih detajet" : "Shiko detajet"}
        </button>
        <dl id={detailsId} hidden={!open} className={styles.details}>
          <dt>Email</dt><dd><a href={`mailto:${seller.contactEmail}`}>{seller.contactEmail}</a></dd>
          <dt>NUI</dt><dd>{seller.taxNumber}</dd>
          <dt>Adresa</dt><dd>{seller.businessAddress}</dd>
          <dt>Kushtet</dt>
          <dd>{seller.termsAcceptedAt ? `Versioni ${seller.termsVersion ?? "?"}, pranuar më ${formatDay(seller.termsAcceptedAt)}` : "Nuk i ka pranuar kushtet e reja"}</dd>
          <dt>Llogaria</dt>
          <dd>
            {seller.payoutAccount ? (
              <>
                {seller.payoutAccount.accountHolder} · <span className={styles.mono}>{maskIban(seller.payoutAccount.iban)}</span>
                <span className={styles.hint}> · ndryshuar {formatWhen(seller.payoutAccount.updatedAt)}</span>
              </>
            ) : "Nuk ka shtuar llogari bankare"}
          </dd>
        </dl>
      </div>
      <div className={styles.actions}>
        {seller.status === "PENDING" && (
          <Button size="sm" variant="primary" disabled={busy} onClick={() => act("approve")}>{busy ? "Po ruhet…" : "Mirato"}</Button>
        )}
        {seller.status === "SUSPENDED" && (
          <Button size="sm" variant="primary" disabled={busy} onClick={() => act("reinstate")}>{busy ? "Po ruhet…" : "Rikthe"}</Button>
        )}
        {seller.status === "APPROVED" && (confirmSuspend ? (
          <div ref={confirmRef} tabIndex={-1} className={styles.confirm} role="group" aria-label={`Konfirmo pezullimin e ${seller.storeName}`}>
            <p><AlertTriangle aria-hidden="true" /> Produktet e dyqanit hiqen nga faqja derisa ta rikthesh. Vazhdo?</p>
            <div className={styles.buttons}>
              <Button size="sm" variant="danger" disabled={busy} onClick={() => act("suspend")}>{busy ? "Po pezullohet…" : "Po, pezulloje"}</Button>
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => setConfirmSuspend(false)}>Anulo</Button>
            </div>
          </div>
        ) : (
          <Button size="sm" variant="danger-outline" onClick={() => setConfirmSuspend(true)}>Pezullo</Button>
        ))}
        {error && <Alert tone="danger" role="alert">{error}</Alert>}
      </div>
    </li>
  );
}

/** Shop applications and shops, by status. */
export function SellersPanel() {
  const pathname = usePathname();
  const params = useSearchParams();
  const status = tabs.includes(params.get("status") ?? "") ? params.get("status") as string : "PENDING";
  const [sellers, setSellers] = useState<Seller[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [notice, setNotice] = useState("");
  const refreshCounts = useRefreshCounts();

  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/admin/sellers", { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error("load");
        setSellers(await response.json() as Seller[]);
      })
      .catch(() => { if (!controller.signal.aborted) setFailed(true); });
    return () => controller.abort();
  }, []);

  function changed(updated: Seller, message: string) {
    setSellers((current) => current?.map((seller) => (seller.id === updated.id ? updated : seller)) ?? null);
    setNotice(message);
    refreshCounts();
  }

  const shown = sellers?.filter((seller) => seller.status === status) ?? [];
  return (
    <div className={styles.panel}>
      <nav className={styles.tabs} aria-label="Gjendja e dyqaneve">
        {tabs.map((tab) => {
          const count = sellers?.filter((seller) => seller.status === tab).length;
          return (
            <Link key={tab} href={`${pathname}?status=${tab}`} scroll={false} className={styles.tab}
              aria-current={tab === status ? "page" : undefined} onClick={() => setNotice("")}>
              {tabLabels[tab]}{count !== undefined && ` (${count})`}
            </Link>
          );
        })}
      </nav>
      <p role="status" className={notice ? styles.notice : "sr-only"}>
        {notice && <CheckCircle2 aria-hidden="true" />}
        {notice}
      </p>
      {failed && <Alert tone="danger" role="alert">Shitësit nuk u ngarkuan. Rifresko faqen.</Alert>}
      {sellers === null && !failed ? (
        <div className={styles.list} aria-busy="true" aria-label="Po ngarkohen shitësit">
          <Skeleton className={styles.skeleton} />
          <Skeleton className={styles.skeleton} />
        </div>
      ) : sellers && shown.length === 0 ? (
        <EmptyState
          icon={<Store aria-hidden="true" />}
          title={status === "PENDING" ? "Asnjë aplikim në pritje" : "Asnjë dyqan këtu"}
          description={status === "PENDING" ? "Kur dikush aplikon të shesë në Pantreg, aplikimi shfaqet këtu." : "Zgjidh një gjendje tjetër më sipër."}
        />
      ) : sellers && (
        <ul className={styles.list}>
          {shown.map((seller) => <SellerRow key={seller.id} seller={seller} onChanged={changed} />)}
        </ul>
      )}
    </div>
  );
}
