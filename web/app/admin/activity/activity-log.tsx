"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { ClipboardCheck } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, EmptyState, Input, Label, NativeSelect, Skeleton } from "@/components/ui/primitives";
import { actionLabel, activityTargetHref, auditActions, formatWhen, orderNumber, targetTypeLabel } from "../labels";
import { roleLabels } from "../staff";
import styles from "./activity.module.css";

type Entry = {
  id: string;
  occurredAt: string;
  actorId: string;
  actorRole: string;
  actorEmail?: string;
  action: string;
  targetType: string;
  targetId: string;
  note?: string;
};
type Page = { items: Entry[]; nextCursor: string };

async function loadPage(filters: URLSearchParams, cursor = ""): Promise<Page> {
  const query = new URLSearchParams(filters);
  if (cursor) query.set("cursor", cursor);
  const response = await fetch(`/api/admin/audit?${query}`, { cache: "no-store" });
  if (!response.ok) throw new Error("load");
  return response.json() as Promise<Page>;
}

function targetText(entry: Entry) {
  if (entry.targetType === "order") return orderNumber(entry.targetId);
  return entry.targetId.length > 16 ? `${entry.targetId.slice(0, 8)}…` : entry.targetId;
}

/** The staff activity log, newest first, with filters kept in the address. */
export function ActivityLog() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const actor = params.get("actor") ?? "";
  const action = params.get("action") ?? "";
  const targetId = params.get("targetId") ?? "";
  const [form, setForm] = useState({ actor, action, targetId });
  const [page, setPage] = useState<Page | null>(null);
  const [failed, setFailed] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);

  useEffect(() => {
    let current = true;
    queueMicrotask(() => { if (current) { setPage(null); setFailed(false); setForm({ actor, action, targetId }); } });
    const filters = new URLSearchParams();
    if (actor) filters.set("actor", actor);
    if (action) filters.set("action", action);
    if (targetId) filters.set("targetId", targetId);
    loadPage(filters)
      .then((next) => { if (current) setPage(next); })
      .catch(() => { if (current) setFailed(true); });
    return () => { current = false; };
  }, [actor, action, targetId]);

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const next = new URLSearchParams();
    if (form.actor.trim()) next.set("actor", form.actor.trim());
    if (form.action) next.set("action", form.action);
    if (form.targetId.trim()) next.set("targetId", form.targetId.trim());
    router.push(next.size ? `${pathname}?${next}` : pathname, { scroll: false });
  }

  async function more() {
    if (!page?.nextCursor) return;
    setLoadingMore(true);
    try {
      const filters = new URLSearchParams(params.toString());
      const next = await loadPage(filters, page.nextCursor);
      setPage({ items: [...page.items, ...next.items], nextCursor: next.nextCursor });
    } catch {
      setFailed(true);
    } finally {
      setLoadingMore(false);
    }
  }

  const filtered = Boolean(actor || action || targetId);
  return (
    <div className={styles.log}>
      <form className={styles.filters} onSubmit={search} role="search" aria-label="Filtro aktivitetin">
        <div className={styles.field}>
          <Label htmlFor="activity-actor">Stafi (email)</Label>
          <Input id="activity-actor" type="search" value={form.actor} autoComplete="off"
            onChange={(event) => setForm({ ...form, actor: event.target.value })} />
        </div>
        <div className={styles.field}>
          <Label htmlFor="activity-action">Veprimi</Label>
          <NativeSelect id="activity-action" value={form.action} onChange={(event) => setForm({ ...form, action: event.target.value })}>
            <option value="">Të gjitha</option>
            {auditActions.map((code) => <option key={code} value={code}>{actionLabel(code)}</option>)}
          </NativeSelect>
        </div>
        <div className={styles.field}>
          <Label htmlFor="activity-target">ID e objektit</Label>
          <Input id="activity-target" type="search" value={form.targetId} autoComplete="off"
            onChange={(event) => setForm({ ...form, targetId: event.target.value })} />
        </div>
        <div className={styles.filterButtons}>
          <Button type="submit" variant="primary">Kërko</Button>
          {filtered && <Button type="button" variant="ghost" onClick={() => router.push(pathname, { scroll: false })}>Pastro</Button>}
        </div>
      </form>

      {failed && <Alert tone="danger" role="alert">Aktiviteti nuk u ngarkua. Rifresko faqen.</Alert>}
      {page === null && !failed ? (
        <Skeleton className={styles.skeleton} aria-label="Po ngarkohet aktiviteti" />
      ) : page && page.items.length === 0 ? (
        <EmptyState
          icon={<ClipboardCheck aria-hidden="true" />}
          title={filtered ? "Asgjë nuk përputhet" : "Ende asnjë veprim"}
          description={filtered ? "Provo filtra të tjerë ose pastroji." : "Vendimet e stafit shfaqen këtu sapo të bëhen."}
        />
      ) : page && (
        <>
          <div className={styles.tableWrap}>
            <table className={styles.table}>
              <caption className="sr-only">Veprimet e stafit, më të rejat në krye</caption>
              <thead>
                <tr>
                  <th scope="col">Koha</th>
                  <th scope="col">Kush</th>
                  <th scope="col">Veprimi</th>
                  <th scope="col">Objekti</th>
                  <th scope="col">Shënimi</th>
                </tr>
              </thead>
              <tbody>
                {page.items.map((entry) => {
                  const href = activityTargetHref(entry.targetType, entry.targetId);
                  return (
                    <tr key={entry.id}>
                      <td className={styles.when}>{formatWhen(entry.occurredAt)}</td>
                      <td>
                        <span className={styles.who}>{entry.actorEmail || entry.actorId.slice(0, 8)}</span>
                        <span className={styles.role}>{roleLabels[entry.actorRole] ?? entry.actorRole}</span>
                      </td>
                      <td>{actionLabel(entry.action)}</td>
                      <td>
                        <span className={styles.targetType}>{targetTypeLabel(entry.targetType)}</span>{" "}
                        {href ? <Link href={href} className={styles.target}>{targetText(entry)}</Link> : <span className={styles.target}>{targetText(entry)}</span>}
                      </td>
                      <td className={styles.note}>{entry.note}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          {page.nextCursor && (
            <Button type="button" onClick={more} disabled={loadingMore} className={styles.more}>
              {loadingMore ? "Po ngarkohen…" : "Më shumë"}
            </Button>
          )}
        </>
      )}
    </div>
  );
}
