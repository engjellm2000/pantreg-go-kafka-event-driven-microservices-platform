"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { Search, SearchX } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, Badge, EmptyState, Input, Label, NativeSelect, Skeleton } from "@/components/ui/primitives";
import { formatPrice } from "../../format-price";
import { formatWhen, orderNumber, orderStatusLabel, paymentMethodLabel, statusTone } from "../labels";
import styles from "./orders.module.css";

type OrderRow = {
  id: string;
  status: string;
  paymentMethod: string;
  totalMinor: number;
  currency: string;
  createdAt: string;
  contactName: string;
  contactEmail: string;
  contactPhone: string;
  deliveryCity: string;
  itemCount: number;
};
type OrderPage = { items: OrderRow[]; nextCursor?: string };

const statuses = ["PENDING_FRAUD_REVIEW", "PENDING_PAYMENT", "PENDING_FINANCE_APPROVAL", "CONFIRMED", "PAID", "REFUND_REQUESTED", "REFUNDED", "CANCELLED", "FAILED", "PENDING_INVENTORY"];

async function loadOrders(q: string, status: string, cursor = ""): Promise<OrderPage> {
  const params = new URLSearchParams();
  if (q) params.set("q", q);
  if (status) params.set("status", status);
  if (cursor) params.set("cursor", cursor);
  const response = await fetch(`/api/admin/orders${params.size ? `?${params}` : ""}`, { cache: "no-store" });
  if (response.status === 400) throw new Error("query");
  if (!response.ok) throw new Error("load");
  return response.json() as Promise<OrderPage>;
}

/** Order search: the query lives in the URL, so a search can be shared and survives a refresh. */
export function OrdersSearch() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const q = params.get("q") ?? "";
  const status = params.get("status") ?? "";
  const [draft, setDraft] = useState(q);
  const [result, setResult] = useState<OrderPage | null>(null);
  const [error, setError] = useState("");
  const [loadingMore, setLoadingMore] = useState(false);

  useEffect(() => {
    let current = true;
    queueMicrotask(() => {
      if (!current) return;
      setDraft(q);
      setResult(null);
      setError("");
    });
    loadOrders(q, status)
      .then((page) => { if (current) setResult(page); })
      .catch((cause: Error) => {
        if (!current) return;
        setResult({ items: [] });
        setError(cause.message === "query"
          ? "Kërko me numrin e porosisë (p.sh. #AB12CD34), një email të plotë ose një numër telefoni."
          : "Porositë nuk u ngarkuan. Provo përsëri.");
      });
    return () => { current = false; };
  }, [q, status]);

  function go(nextQ: string, nextStatus: string) {
    const next = new URLSearchParams();
    if (nextQ.trim()) next.set("q", nextQ.trim());
    if (nextStatus) next.set("status", nextStatus);
    router.push(next.size ? `${pathname}?${next}` : pathname, { scroll: false });
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    go(draft, status);
  }

  async function more() {
    if (!result?.nextCursor) return;
    setLoadingMore(true);
    try {
      const page = await loadOrders(q, status, result.nextCursor);
      setResult({ items: [...result.items, ...page.items], nextCursor: page.nextCursor });
    } catch {
      setError("Porositë e tjera nuk u ngarkuan. Provo përsëri.");
    } finally {
      setLoadingMore(false);
    }
  }

  return (
    <div className={styles.page}>
      <form className={styles.search} role="search" onSubmit={submit}>
        <div className={styles.queryField}>
          <Label htmlFor="order-query">Kërko</Label>
          <Input
            id="order-query"
            type="search"
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            placeholder="#AB12CD34, email ose telefon"
            autoComplete="off"
            spellCheck={false}
          />
        </div>
        <div className={styles.statusField}>
          <Label htmlFor="order-status">Gjendja</Label>
          <NativeSelect id="order-status" value={status} onChange={(event) => go(q, event.target.value)}>
            <option value="">Të gjitha</option>
            {statuses.map((value) => <option key={value} value={value}>{orderStatusLabel(value)}</option>)}
          </NativeSelect>
        </div>
        <Button type="submit" variant="primary" className={styles.searchButton}>
          <Search aria-hidden="true" />
          Kërko
        </Button>
      </form>

      {error && <Alert tone="danger" role="alert">{error}</Alert>}

      {result === null ? (
        <div className={styles.loading} aria-busy="true" aria-label="Po ngarkohen porositë">
          {[0, 1, 2, 3].map((row) => <Skeleton key={row} className={styles.rowSkeleton} />)}
        </div>
      ) : result.items.length === 0 ? (
        !error && (
          <EmptyState
            icon={<SearchX aria-hidden="true" />}
            title={q || status ? "Asnjë porosi nuk përputhet" : "Ende s'ka porosi"}
            description="Kërko me numrin e porosisë (8 shkronjat pas #), emailin e plotë të klientit ose numrin e telefonit. Mund të filtrosh edhe sipas gjendjes."
          />
        )
      ) : (
        <>
          <div className={styles.tableWrap}>
            <table className={styles.table}>
              <caption className="sr-only">
                {q ? `Porositë për „${q}”` : "Porositë më të reja"}
              </caption>
              <thead>
                <tr>
                  <th scope="col">Porosia</th>
                  <th scope="col">Data</th>
                  <th scope="col">Klienti</th>
                  <th scope="col">Qyteti</th>
                  <th scope="col" className={styles.number}>Totali</th>
                  <th scope="col">Pagesa</th>
                  <th scope="col">Gjendja</th>
                </tr>
              </thead>
              <tbody>
                {result.items.map((order) => (
                  <tr key={order.id}>
                    <th scope="row">
                      <Link href={`/admin/orders/${encodeURIComponent(order.id)}`} className={styles.orderLink}>
                        {orderNumber(order.id)}
                      </Link>
                      <span className={styles.subtle}>{order.itemCount === 1 ? "1 artikull" : `${order.itemCount} artikuj`}</span>
                    </th>
                    <td className={styles.nowrap}>{formatWhen(order.createdAt)}</td>
                    <td>
                      <span className={styles.customer}>{order.contactName}</span>
                      <span className={styles.subtle}>{order.contactEmail}</span>
                      <span className={styles.subtle}>{order.contactPhone}</span>
                    </td>
                    <td>{order.deliveryCity}</td>
                    <td className={styles.number}>{formatPrice(order.totalMinor, order.currency)}</td>
                    <td>{paymentMethodLabel(order.paymentMethod)}</td>
                    <td><Badge tone={statusTone(order.status)}>{orderStatusLabel(order.status)}</Badge></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {result.nextCursor && (
            <Button type="button" onClick={more} disabled={loadingMore} className={styles.more}>
              {loadingMore ? "Po ngarkohen…" : "Më shumë"}
            </Button>
          )}
        </>
      )}
    </div>
  );
}
