"use client";

import { type FormEvent, useEffect, useState } from "react";

/** Lets a seller read and set the sellable quantity of one listing they own. */
export function StockControl({ listingId, disabled }: { listingId: string; disabled?: boolean }) {
  const [quantity, setQuantity] = useState("");
  const [state, setState] = useState<"loading" | "idle" | "saving">("loading");
  const [message, setMessage] = useState("");

  useEffect(() => {
    let cancelled = false;
    fetch(`/api/seller/products/${encodeURIComponent(listingId)}/stock`, { cache: "no-store" })
      .then(async (response) => {
        const body = await response.json();
        if (cancelled) return;
        if (response.ok && Number.isInteger(body.availableQuantity)) setQuantity(String(body.availableQuantity));
        else setMessage(body.error ?? "Stoku nuk u ngarkua.");
      })
      .catch(() => { if (!cancelled) setMessage("Stoku nuk u ngarkua."); })
      .finally(() => { if (!cancelled) setState("idle"); });
    return () => { cancelled = true; };
  }, [listingId]);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = Number(quantity);
    if (!Number.isInteger(parsed) || parsed < 0 || parsed > 1_000_000) {
      setMessage("Vendos një numër të plotë nga 0 deri në 1 000 000.");
      return;
    }
    setState("saving");
    setMessage("");
    try {
      const response = await fetch(`/api/seller/products/${encodeURIComponent(listingId)}/stock`, {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ availableQuantity: parsed }),
      });
      const body = await response.json();
      setMessage(response.ok ? "Stoku u ruajt." : body.error ?? "Stoku nuk u ruajt.");
    } catch {
      setMessage("Stoku nuk u ruajt.");
    } finally {
      setState("idle");
    }
  }

  return <form className="seller-stock-form" onSubmit={save} aria-busy={state !== "idle"}>
    <label>
      Stoku i disponueshëm
      <input type="number" min={0} max={1_000_000} step={1} inputMode="numeric" value={quantity}
        onChange={(event) => setQuantity(event.currentTarget.value)} disabled={disabled || state !== "idle"} required />
    </label>
    <button className="button button-secondary" type="submit" disabled={disabled || state !== "idle"}>
      {state === "saving" ? "Po ruhet…" : "Ruaj stokun"}
    </button>
    {message && <small role="status">{message}</small>}
  </form>;
}
