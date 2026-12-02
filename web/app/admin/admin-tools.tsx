"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { formatPrice } from "../format-price";

type FoundUser = { id: string; email: string; displayName: string; verified: boolean; mfaEnabled: boolean; roles: string[] };
type Coupon = {
  code: string; percentBps?: number; amountMinor?: number; currency?: string; minSubtotalMinor: number;
  endsAt?: string; maxRedemptions?: number; maxPerCustomer?: number; redemptions: number; active: boolean;
};

const staffRoles = ["SUPPORT_AGENT", "FINANCE_AGENT", "WAREHOUSE_AGENT", "ADMIN", "SUPER_ADMIN"];

/** Look up a user by email and grant or revoke staff roles (audited server-side). */
export function UserRoles() {
  const [user, setUser] = useState<FoundUser | null>(null);
  const [email, setEmail] = useState("");
  const [error, setError] = useState("");
  const [role, setRole] = useState(staffRoles[0]);

  async function lookup(event?: FormEvent<HTMLFormElement>) {
    event?.preventDefault();
    setError("");
    const response = await fetch(`/api/admin/users/lookup?email=${encodeURIComponent(email)}`, { cache: "no-store" });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
      setUser(null);
      setError(response.status === 404 ? "Përdoruesi nuk u gjet." : body.error ?? "Kërkimi dështoi.");
      return;
    }
    setUser(body);
  }

  async function change(method: "POST" | "DELETE", target: string) {
    if (!user) return;
    setError("");
    const response = await fetch(method === "POST"
      ? `/api/admin/users/${encodeURIComponent(user.id)}/roles`
      : `/api/admin/users/${encodeURIComponent(user.id)}/roles/${encodeURIComponent(target)}`, {
      method,
      headers: { "content-type": "application/json" },
      body: method === "POST" ? JSON.stringify({ role: target }) : undefined,
    });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
      setError(body.error ?? "Ndryshimi i rolit dështoi.");
      return;
    }
    await lookup();
  }

  return <section>
    <h2 className="admin-section-heading">Rolet e stafit</h2>
    <form className="order-actions" onSubmit={lookup}>
      <input type="email" required placeholder="email@shembull.com" value={email} onChange={(event) => setEmail(event.currentTarget.value)} />
      <button className="outline-button" type="submit">Kërko</button>
    </form>
    {error && <p className="form-error" role="alert">{error}</p>}
    {user && <article className="invoice-card">
      <div>
        <h3>{user.displayName}</h3>
        <p>{user.email} · {user.verified ? "i verifikuar" : "i paverifikuar"} · MFA {user.mfaEnabled ? "aktiv" : "jo aktiv"}</p>
        <p>Rolet: {user.roles.length ? user.roles.map((current) => <span key={current} className="invoice-status">
          {current} {current !== "CUSTOMER" && <button className="text-button" type="button" onClick={() => void change("DELETE", current)}>×</button>}
        </span>) : "—"}</p>
      </div>
      <div className="invoice-actions">
        <select value={role} onChange={(event) => setRole(event.currentTarget.value)}>
          {staffRoles.map((option) => <option key={option} value={option}>{option}</option>)}
        </select>
        <button className="outline-button" type="button" onClick={() => void change("POST", role)}>Jep rolin</button>
      </div>
    </article>}
  </section>;
}

/** Platform-funded coupons: create, list, deactivate. */
export function Coupons() {
  const [items, setItems] = useState<Coupon[]>([]);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    const response = await fetch("/api/admin/coupons/list", { cache: "no-store" });
    if (response.ok) setItems(((await response.json()) as { items?: Coupon[] }).items ?? []);
  }, []);
  useEffect(() => { queueMicrotask(() => { void load(); }); }, [load]);

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    const form = new FormData(event.currentTarget);
    const kind = String(form.get("kind"));
    const value = Number(String(form.get("value") ?? "").replace(",", "."));
    const maxRedemptions = Number(form.get("maxRedemptions") || 0);
    const maxPerCustomer = Number(form.get("maxPerCustomer") || 0);
    const endsAt = String(form.get("endsAt") ?? "");
    const payload: Record<string, unknown> = {
      code: String(form.get("code") ?? "").toUpperCase(),
      minSubtotalMinor: Math.round(Number(String(form.get("minSubtotal") || "0").replace(",", ".")) * 100),
      ...(kind === "percent" ? { percentBps: Math.round(value * 100) } : { amountMinor: Math.round(value * 100), currency: "EUR" }),
      ...(maxRedemptions > 0 ? { maxRedemptions } : {}),
      ...(maxPerCustomer > 0 ? { maxPerCustomer } : {}),
      ...(endsAt ? { endsAt: new Date(endsAt).toISOString() } : {}),
    };
    const response = await fetch("/api/admin/coupons/create", {
      method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(payload),
    });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
      setError(body.error ?? "Kuponi nuk u krijua.");
      return;
    }
    event.currentTarget.reset();
    await load();
  }

  async function deactivate(code: string) {
    await fetch(`/api/admin/coupons/${encodeURIComponent(code)}/deactivate`, { method: "POST" });
    await load();
  }

  return <section>
    <h2 className="admin-section-heading">Kuponët</h2>
    <form className="order-actions" onSubmit={create}>
      <input name="code" required maxLength={40} placeholder="KODI" pattern="[A-Za-z0-9_-]+" aria-label="Kodi i kuponit" />
      <select name="kind" defaultValue="percent" aria-label="Lloji i zbritjes"><option value="percent">%</option><option value="amount">€</option></select>
      <input name="value" required inputMode="decimal" placeholder="Vlera" aria-label="Vlera e zbritjes" />
      <input name="minSubtotal" inputMode="decimal" placeholder="Porosia min. (€)" aria-label="Porosia minimale në euro" />
      <input name="maxRedemptions" type="number" min={1} placeholder="Përdorime max." aria-label="Përdorime gjithsej (maksimumi)" />
      <input name="maxPerCustomer" type="number" min={1} placeholder="Për klient max." aria-label="Përdorime për klient (maksimumi); kërkon llogari" title="Kërkon që klienti të jetë i kyçur" />
      <input name="endsAt" type="datetime-local" aria-label="Skadon më" />
      <button className="outline-button" type="submit">Krijo</button>
    </form>
    {error && <p className="form-error" role="alert">{error}</p>}
    <div className="invoice-list">{items.map((coupon) => <article className="invoice-card" key={coupon.code}>
      <div>
        <span className="invoice-status">{coupon.active ? "AKTIV" : "JOAKTIV"}</span>
        <h3>{coupon.code}</h3>
        <p>{coupon.percentBps ? `${coupon.percentBps / 100}%` : formatPrice(coupon.amountMinor ?? 0, coupon.currency ?? "EUR")}
          {coupon.minSubtotalMinor > 0 ? ` · min. ${formatPrice(coupon.minSubtotalMinor, "EUR")}` : ""}
          {` · përdorur ${coupon.redemptions}${coupon.maxRedemptions ? `/${coupon.maxRedemptions}` : ""}`}
          {coupon.maxPerCustomer ? ` · ${coupon.maxPerCustomer} për klient` : ""}</p>
      </div>
      {coupon.active && <div className="invoice-actions"><button className="text-button" type="button" onClick={() => void deactivate(coupon.code)}>Çaktivizo</button></div>}
    </article>)}</div>
  </section>;
}
