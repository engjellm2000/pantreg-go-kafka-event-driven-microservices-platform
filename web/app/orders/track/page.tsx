"use client";

import Link from "next/link";
import { FormEvent, useEffect, useState } from "react";
import { getGuestOrderTracking } from "../../cart-provider";

type TrackedOrder = {
  id: string;
  checkoutId?: string;
  status: string;
};

function orderLabel(status: string) {
  return ({
    PENDING_INVENTORY: "Po konfirmohet",
    PENDING_FRAUD_REVIEW: "Po verifikohet",
    PENDING_PAYMENT: "Në pritje të pagesës",
    PENDING_FINANCE_APPROVAL: "Në pritje të aprovimit për këste",
    CONFIRMED: "E konfirmuar — paguhet në dorëzim",
    PAID: "U pagua",
    REFUNDED: "U rimbursoj",
    CANCELLED: "U anulua",
    FAILED: "Nuk u përfundua",
  } as Record<string, string>)[status] ?? status;
}

export default function GuestOrderTrackingPage() {
  const [initial] = useState(() => {
    if (typeof window === "undefined") return { reference: "", key: "" };
    const reference = new URLSearchParams(window.location.search).get("reference")?.trim() ?? "";
    const saved = reference ? getGuestOrderTracking(reference) : null;
    return { reference, key: saved?.key ?? "" };
  });
  const [reference, setReference] = useState(initial.reference);
  const [key, setKey] = useState(initial.key);
  const [order, setOrder] = useState<TrackedOrder | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [checked, setChecked] = useState(false);
  const [copied, setCopied] = useState("");

  useEffect(() => {
    if (!initial.reference || !initial.key) return;
    queueMicrotask(() => { void lookup(initial.reference, initial.key); });
  }, [initial.key, initial.reference]);

  async function lookup(checkoutId: string, idempotencyKey: string) {
    if (!checkoutId.trim() || !idempotencyKey.trim()) {
      setError("Vendos referencën dhe çelësin e porosisë.");
      return;
    }
    setLoading(true);
    setError("");
    setChecked(true);
    setOrder(null);
    try {
      const response = await fetch("/api/orders", {
        headers: { "idempotency-key": idempotencyKey.trim() },
        cache: "no-store",
      });
      if (!response.ok) {
        setError(response.status === 401
          ? "Referenca ose çelësi i porosisë nuk përputhen."
          : "Statusi i porosisë nuk u ngarkua tani. Provo përsëri.");
        return;
      }
      const orders = await response.json() as TrackedOrder[];
      const match = Array.isArray(orders)
        ? orders.find((item) => item.checkoutId === checkoutId)
        : undefined;
      if (!match) {
        setError("Porosia ende po përpunohet. Rifresko pas pak sekondash.");
        return;
      }
      setOrder(match);
    } catch {
      setError("Nuk u lidhëm me shërbimin e porosive. Provo përsëri.");
    } finally {
      setLoading(false);
    }
  }

  async function copyText(value: string, label: string) {
    if (!value) return;
    try {
      await navigator.clipboard.writeText(value);
      setCopied(label);
      window.setTimeout(() => setCopied(""), 2_000);
    } catch {
      setCopied("Nuk u kopjua");
    }
  }

  function timelineStep(status: string) {
    if (["CONFIRMED", "PAID", "REFUNDED"].includes(status)) return 3;
    if (status !== "CANCELLED" && status !== "FAILED") return 2;
    return 0;
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void lookup(reference, key);
  }

  return (
    <main className="auth-page">
      <section className="guest-order-track">
        <h1>Gjurmë porosinë</h1>
        <p>Kontrollo statusin me referencën e porosisë pa llogari.</p>
        <form onSubmit={submit}>
          <label>
            Referenca e porosisë
            <input
              required
              value={reference}
              onChange={(event) => setReference(event.target.value)}
              placeholder="p.sh. 2f4c..."
            />
            {reference && (
              <button
                className="tracking-copy"
                type="button"
                onClick={() => void copyText(reference, "Referenca")}
              >
                Kopjo referencën
              </button>
            )}
          </label>
          <label>
            Çelësi i porosisë
            <input
              required
              value={key}
              onChange={(event) => setKey(event.target.value)}
              placeholder="ID privat i përdorur gjatë porosisë"
            />
            {key && (
              <button
                className="tracking-copy"
                type="button"
                onClick={() => void copyText(key, "Çelësi")}
              >
                Kopjo çelësin
              </button>
            )}
          </label>
          {copied && <p className="tracking-copied" role="status">{copied === "Nuk u kopjua" ? copied : `${copied} u kopjua.`}</p>}
          <button className="button" type="submit" disabled={loading}>
            {loading ? "Po kontrollojmë…" : "Shfaq statusin"}
          </button>
        </form>
        {error && <p className="form-error" role="alert">{error}</p>}
        {order && (
          <div className="guest-order-result" role="status">
            <span>Porosia #{order.id.slice(0, 8).toUpperCase()}</span>
            <strong>{orderLabel(order.status)}</strong>
            {order.status !== "CANCELLED" && order.status !== "FAILED" && (
              <ol className="tracking-timeline" aria-label="Përparimi i porosisë">
                {["U regjistrua", "Po përpunohet", "U përfundua"].map((step, index) => (
                  <li className={timelineStep(order.status) >= index + 1 ? "done" : ""} key={step}>
                    <span aria-hidden="true" />
                    <b>{step}</b>
                  </li>
                ))}
              </ol>
            )}
            <button
              className="tracking-refresh text-button"
              type="button"
              disabled={loading}
              onClick={() => void lookup(reference, key)}
            >
              Rifresko statusin
            </button>
          </div>
        )}
        {checked && !loading && !error && !order && <p>Porosia ende po përpunohet.</p>}
        <Link className="back-link" href="/">Kthehu në dyqan</Link>
      </section>
    </main>
  );
}
