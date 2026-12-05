"use client";
import "../auth-styles.css";
import AuthShell from "../auth-shell";

import Link from "next/link";
import { FormEvent, useState } from "react";

export default function ResetPasswordPage() {
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const password = String(form.get("password") ?? "");
    if (password !== String(form.get("confirm") ?? "")) {
      setError("Fjalëkalimet nuk përputhen.");
      return;
    }
    const token = new URLSearchParams(window.location.search).get("token") ?? "";
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/auth/password/reset", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ token, newPassword: password }),
      });
      if (!response.ok) {
        setError(response.status === 400 ? "Lidhja është e pavlefshme ose ka skaduar. Kërko një lidhje të re." : "Fjalëkalimi nuk u ndryshua. Provo përsëri.");
        return;
      }
      setDone(true);
    } catch {
      setError("Nuk mund të lidhemi me shërbimin e llogarisë.");
    } finally {
      setBusy(false);
    }
  }

  return <AuthShell><section className="auth-card">
    <h1>Fjalëkalim i ri</h1>
    {done ? <p className="auth-message" role="status">Fjalëkalimi u ndryshua dhe u dole nga të gjitha pajisjet. <Link href="/login">Kyçu tani</Link>.</p> :
      <form onSubmit={submit} aria-busy={busy}>
        <label>Fjalëkalimi i ri<input required name="password" type="password" minLength={12} maxLength={128} autoComplete="new-password" /></label>
        <label>Përsërite<input required name="confirm" type="password" minLength={12} maxLength={128} autoComplete="new-password" /></label>
        {error && <p className="form-error" role="alert">{error}</p>}
        <button className="button auth-submit" type="submit" disabled={busy}>{busy ? "Po ruhet…" : "Ruaj fjalëkalimin"}</button>
      </form>}
    {!done && <p className="auth-switch"><Link href="/forgot-password">Kërko një lidhje të re</Link></p>}
  </section></AuthShell>;
}
