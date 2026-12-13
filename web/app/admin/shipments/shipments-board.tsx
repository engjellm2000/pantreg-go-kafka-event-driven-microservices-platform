"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { CheckCircle2, PackageOpen, Truck } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, Badge, EmptyState, Input, Label, Skeleton } from "@/components/ui/primitives";
import { formatWhen, nextShipmentStatuses, orderNumber, paymentMethodLabel, shipmentStatusLabel, statusTone, waitingFor } from "../labels";
import { useRefreshCounts } from "../admin-shell";
import styles from "./shipments.module.css";

type Shipment = {
  id: string;
  orderId: string;
  sellerName: string;
  status: string;
  paymentMethod?: string;
  courier: string;
  trackingNumber: string;
  recipientName: string;
  recipientPhone: string;
  address: string;
  city: string;
  postalCode: string;
  itemCount: number;
  createdAt: string;
  updatedAt: string;
};
type ShipmentPage = { items: Shipment[]; nextCursor?: string };

const tabs = ["READY", "DISPATCHED", "IN_TRANSIT", "DELIVERED", "AWAITING_PAYMENT", "CANCELLED"];
const moveLabels: Record<string, string> = {
  DISPATCHED: "Shëno të nisur",
  IN_TRANSIT: "Shëno në rrugë",
  DELIVERED: "Shëno të dorëzuar",
};

async function loadShipments(status: string, orderId: string, cursor = ""): Promise<ShipmentPage> {
  const params = new URLSearchParams({ status });
  if (orderId) params.set("orderId", orderId);
  if (cursor) params.set("cursor", cursor);
  const response = await fetch(`/api/admin/shipments?${params}`, { cache: "no-store" });
  if (!response.ok) throw new Error("load");
  return response.json() as Promise<ShipmentPage>;
}

function MoveControls({ shipment, onMoved }: { shipment: Shipment; onMoved: (updated: Shipment, message: string) => void }) {
  const [dispatching, setDispatching] = useState(false);
  const [courier, setCourier] = useState(shipment.courier);
  const [tracking, setTracking] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const trackingRef = useRef<HTMLInputElement>(null);

  // The button that opened the form is gone: keyboard focus moves into the form.
  useEffect(() => {
    if (dispatching) trackingRef.current?.focus();
  }, [dispatching]);

  async function move(status: string, extra: Record<string, string> = {}) {
    setBusy(status);
    setError("");
    try {
      const response = await fetch(`/api/admin/shipments/${encodeURIComponent(shipment.id)}/status`, {
        method: "PATCH",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ status, ...extra }),
      });
      if (!response.ok) {
        setError(response.status === 409
          ? "Dërgesa ka ndryshuar ndërkohë. Rifresko listën."
          : response.status === 403 ? "Roli yt nuk mund t'i lëvizë dërgesat." : "Gjendja nuk u ndryshua. Provo përsëri.");
        return;
      }
      const updated = { ...shipment, ...(await response.json() as Partial<Shipment>), status };
      onMoved(updated, `Dërgesa e porosisë ${orderNumber(shipment.orderId)}: ${shipmentStatusLabel(status)}.`);
    } catch {
      setError("Gjendja nuk u ndryshua. Kontrollo lidhjen dhe provo përsëri.");
    } finally {
      setBusy("");
    }
  }

  function dispatch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!tracking.trim()) return;
    void move("DISPATCHED", { courier: courier.trim(), trackingNumber: tracking.trim() });
  }

  const next = nextShipmentStatuses(shipment.status);
  if (next.length === 0) return null;
  const formId = `dispatch-${shipment.id}`;
  return (
    <div className={styles.controls}>
      {dispatching ? (
        <form className={styles.dispatch} onSubmit={dispatch} aria-label={`Nis dërgesën e porosisë ${orderNumber(shipment.orderId)}`}>
          <div className={styles.field}>
            <Label htmlFor={`${formId}-courier`}>Postieri</Label>
            <Input id={`${formId}-courier`} value={courier} maxLength={80} onChange={(event) => setCourier(event.target.value)} />
          </div>
          <div className={styles.field}>
            <Label htmlFor={`${formId}-tracking`}>Numri i gjurmimit</Label>
            <Input ref={trackingRef} id={`${formId}-tracking`} value={tracking} maxLength={80} required autoComplete="off"
              onChange={(event) => setTracking(event.target.value)} />
          </div>
          <div className={styles.buttons}>
            <Button type="submit" variant="primary" size="sm" disabled={!tracking.trim() || busy !== ""}>
              {busy ? "Po ruhet…" : "Nise"}
            </Button>
            <Button type="button" variant="ghost" size="sm" onClick={() => setDispatching(false)}>Anulo</Button>
          </div>
        </form>
      ) : (
        <div className={styles.buttons}>
          {next.map((status) => (
            <Button key={status} size="sm" variant={status === "DELIVERED" ? "primary" : "secondary"} disabled={busy !== ""}
              onClick={() => (status === "DISPATCHED" ? setDispatching(true) : void move(status))}>
              {busy === status ? "Po ruhet…" : moveLabels[status] ?? shipmentStatusLabel(status)}
            </Button>
          ))}
        </div>
      )}
      {error && <Alert tone="danger" role="alert">{error}</Alert>}
    </div>
  );
}

/** Shipments by status, for packing and handing over to couriers. */
export function ShipmentsBoard({ canMove, canOpenOrders }: { canMove: boolean; canOpenOrders: boolean }) {
  const pathname = usePathname();
  const params = useSearchParams();
  const status = tabs.includes(params.get("status") ?? "") ? params.get("status") as string : "READY";
  const orderId = params.get("orderId") ?? "";
  const [page, setPage] = useState<ShipmentPage | null>(null);
  const [failed, setFailed] = useState(false);
  const [notice, setNotice] = useState("");
  const [now, setNow] = useState(0);
  const [loadingMore, setLoadingMore] = useState(false);
  const refreshCounts = useRefreshCounts();

  useEffect(() => {
    let current = true;
    queueMicrotask(() => { if (current) { setPage(null); setFailed(false); } });
    loadShipments(status, orderId)
      .then((next) => { if (current) { setNow(Date.now()); setPage(next); } })
      .catch(() => { if (current) setFailed(true); });
    return () => { current = false; };
  }, [status, orderId]);

  function tabHref(nextStatus: string) {
    const next = new URLSearchParams({ status: nextStatus });
    if (orderId) next.set("orderId", orderId);
    return `${pathname}?${next}`;
  }

  function moved(updated: Shipment, message: string) {
    setPage((current) => current && { ...current, items: current.items.filter((item) => item.id !== updated.id) });
    setNotice(message);
    refreshCounts();
  }

  async function more() {
    if (!page?.nextCursor) return;
    setLoadingMore(true);
    try {
      const next = await loadShipments(status, orderId, page.nextCursor);
      setPage({ items: [...page.items, ...next.items], nextCursor: next.nextCursor });
    } catch {
      setFailed(true);
    } finally {
      setLoadingMore(false);
    }
  }

  return (
    <div className={styles.board}>
      <nav className={styles.tabs} aria-label="Gjendja e dërgesave">
        {tabs.map((tab) => (
          <Link key={tab} href={tabHref(tab)} scroll={false} aria-current={tab === status ? "page" : undefined}
            className={styles.tab} onClick={() => setNotice("")}>
            {shipmentStatusLabel(tab)}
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
      {failed && <Alert tone="danger" role="alert">Dërgesat nuk u ngarkuan. Rifresko faqen.</Alert>}
      {page === null && !failed ? (
        <div className={styles.list} aria-busy="true" aria-label="Po ngarkohen dërgesat">
          {[0, 1, 2].map((row) => <Skeleton key={row} className={styles.skeleton} />)}
        </div>
      ) : page && page.items.length === 0 ? (
        <EmptyState
          icon={status === "READY" ? <PackageOpen aria-hidden="true" /> : <Truck aria-hidden="true" />}
          title={status === "READY" ? "Asnjë paketë për t'u nisur" : "Asnjë dërgesë këtu"}
          description={status === "READY" ? "Kur një porosi paguhet ose konfirmohet, paketat e saj shfaqen këtu." : "Zgjidh një gjendje tjetër më sipër."}
        />
      ) : page && (
        <>
          <ul className={styles.list}>
            {page.items.map((shipment) => (
              <li key={shipment.id} className={styles.row}>
                <div className={styles.main}>
                  <div className={styles.titleLine}>
                    {canOpenOrders ? (
                      <Link href={`/admin/orders/${encodeURIComponent(shipment.orderId)}`} className={styles.order}>{orderNumber(shipment.orderId)}</Link>
                    ) : (
                      <span className={styles.order}>{orderNumber(shipment.orderId)}</span>
                    )}
                    <Badge tone={statusTone(shipment.status)}>{shipmentStatusLabel(shipment.status)}</Badge>
                    {shipment.paymentMethod === "COD" && <Badge tone="brand">{paymentMethodLabel("COD")}</Badge>}
                  </div>
                  <p className={styles.meta}>
                    <strong>{shipment.sellerName}</strong> · {shipment.itemCount === 1 ? "1 artikull" : `${shipment.itemCount} artikuj`} · pret prej {waitingFor(shipment.updatedAt, now)}
                  </p>
                  <p className={styles.meta}>
                    {shipment.recipientName}, {shipment.recipientPhone} · {shipment.address}, {shipment.postalCode} {shipment.city}
                  </p>
                  {shipment.trackingNumber && (
                    <p className={styles.meta}>{shipment.courier} · <span className={styles.mono}>{shipment.trackingNumber}</span></p>
                  )}
                  <p className={styles.time}>Krijuar {formatWhen(shipment.createdAt)}</p>
                </div>
                {canMove && <MoveControls shipment={shipment} onMoved={moved} />}
              </li>
            ))}
          </ul>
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
