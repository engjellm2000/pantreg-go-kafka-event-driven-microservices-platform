"use client";

import { useCallback, useEffect, useState } from "react";
import { formatPrice } from "../format-price";

type Line = { productId: string; quantity: number; unitPriceMinor: number };
type Shipment = {
  id: string;
  orderId: string;
  status: string;
  courier: string;
  trackingNumber?: string;
  lines: Line[];
  recipientName: string;
  recipientPhone: string;
  address: string;
  city: string;
  postalCode?: string;
  note?: string;
  createdAt: string;
};
type Balance = { availableMinor: number; pendingMinor: number; currency: string };
type Earnings = { balances: Balance[]; nextReleaseAt?: string | null };

const statusLabels: Record<string, string> = {
  AWAITING_PAYMENT: "Në pritje të pagesës",
  READY: "Gati për dërgim",
  DISPATCHED: "U dërgua",
  IN_TRANSIT: "Në rrugë",
  DELIVERED: "U dorëzua",
  CANCELLED: "U anulua",
};

/** The seller's own shipments: pack, dispatch with tracking, confirm delivery. */
export function SellerShipments() {
  const [items, setItems] = useState<Shipment[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [tracking, setTracking] = useState<Record<string, { courier: string; number: string }>>({});

  const load = useCallback(async () => {
    try {
      const response = await fetch("/api/seller/shipments", { cache: "no-store" });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Porositë nuk u ngarkuan.");
      setItems(Array.isArray(body.items) ? body.items : []);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Porositë nuk u ngarkuan.");
    }
  }, []);

  useEffect(() => { queueMicrotask(() => { void load(); }); }, [load]);

  async function move(shipment: Shipment, status: string) {
    const details = tracking[shipment.id] ?? { courier: "", number: "" };
    if (status === "DISPATCHED" && (!details.courier.trim() || !details.number.trim())) {
      setError("Shkruaj korrierin dhe numrin e gjurmimit para dërgimit.");
      return;
    }
    setBusy(shipment.id);
    setError("");
    try {
      const response = await fetch(`/api/seller/shipments/${encodeURIComponent(shipment.id)}/status`, {
        method: "PATCH",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ status, courier: details.courier.trim(), trackingNumber: details.number.trim() }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(body.error ?? "Statusi nuk u ndryshua.");
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Statusi nuk u ndryshua.");
    } finally {
      setBusy("");
    }
  }

  return <section className="seller-management" aria-labelledby="seller-orders-heading">
    <div className="seller-listings-heading">
      <div>
        <h2 id="seller-orders-heading">Porositë për dërgim</h2>
        <p>Paketo artikujt, shëno korrierin dhe numrin e gjurmimit, pastaj konfirmo dorëzimin.</p>
      </div>
      <button className="button seller-refresh" type="button" onClick={() => void load()}>Rifresko</button>
    </div>
    {error && <p className="form-error" role="alert">{error}</p>}
    {items.length === 0 ? <p className="seller-listings-empty">Nuk ke porosi ende.</p> : <ul className="seller-listings">
      {items.map((shipment) => <li className="seller-listing" key={shipment.id}>
        <div className="seller-listing-details">
          <span className={`seller-listing-state ${shipment.status.toLowerCase()}`}>{statusLabels[shipment.status] ?? shipment.status}</span>
          <h3>Porosia #{shipment.orderId.slice(0, 8).toUpperCase()}</h3>
          {shipment.lines.map((line) => <p key={line.productId}>{line.quantity} × {line.productId} · {formatPrice(line.unitPriceMinor, "EUR")}</p>)}
          {shipment.status !== "AWAITING_PAYMENT" && shipment.status !== "CANCELLED" && <small>
            {shipment.recipientName} · {shipment.recipientPhone} · {shipment.address}, {shipment.city} {shipment.postalCode}
            {shipment.note ? ` · ${shipment.note}` : ""}
          </small>}
          {shipment.trackingNumber && <small>{shipment.courier} · {shipment.trackingNumber}</small>}
        </div>
        <div className="seller-listing-actions">
          {shipment.status === "READY" && <>
            <label>Korrieri<input maxLength={80} value={tracking[shipment.id]?.courier ?? ""}
              onChange={(event) => { const courier = event.currentTarget.value; setTracking((current) => ({ ...current, [shipment.id]: { courier, number: current[shipment.id]?.number ?? "" } })); }} /></label>
            <label>Nr. gjurmimit<input maxLength={80} value={tracking[shipment.id]?.number ?? ""}
              onChange={(event) => { const number = event.currentTarget.value; setTracking((current) => ({ ...current, [shipment.id]: { courier: current[shipment.id]?.courier ?? "", number } })); }} /></label>
            <button className="button" type="button" disabled={busy === shipment.id} onClick={() => void move(shipment, "DISPATCHED")}>Shëno si të dërguar</button>
          </>}
          {(shipment.status === "DISPATCHED" || shipment.status === "IN_TRANSIT") &&
            <button className="button" type="button" disabled={busy === shipment.id} onClick={() => void move(shipment, "DELIVERED")}>Konfirmo dorëzimin</button>}
        </div>
      </li>)}
    </ul>}
  </section>;
}

/** Earnings: pending (inside the refund window) and available for payout. */
export function SellerEarnings() {
  const [earnings, setEarnings] = useState<Earnings | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    fetch("/api/seller/earnings", { cache: "no-store" })
      .then(async (response) => {
        const body = await response.json();
        if (!response.ok) throw new Error(body.error ?? "Fitimet nuk u ngarkuan.");
        setEarnings(body);
      })
      .catch((cause) => setError(cause instanceof Error ? cause.message : "Fitimet nuk u ngarkuan."));
  }, []);

  return <section className="seller-management" aria-labelledby="seller-earnings-heading">
    <h2 id="seller-earnings-heading">Fitimet</h2>
    {error && <p className="form-error" role="alert">{error}</p>}
    {earnings && (earnings.balances.length === 0 ? <p className="seller-listings-empty">Ende nuk ke fitime. Shitjet shfaqen këtu pasi të paguhen.</p> :
      <dl>{earnings.balances.map((balance) => <div key={balance.currency}>
        <dt>Në pritje ({balance.currency})</dt><dd>{formatPrice(balance.pendingMinor, balance.currency)}</dd>
        <dt>Në dispozicion për pagesë</dt><dd>{formatPrice(balance.availableMinor, balance.currency)}</dd>
      </div>)}</dl>)}
    {earnings?.nextReleaseAt && <small>Lirimi i radhës: {new Date(earnings.nextReleaseAt).toLocaleDateString("sq-AL")}</small>}
  </section>;
}
