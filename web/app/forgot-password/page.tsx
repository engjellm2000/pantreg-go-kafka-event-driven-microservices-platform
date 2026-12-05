"use client";
import "../auth-styles.css";
import AuthShell from "../auth-shell";

import Link from "next/link";
import { FormEvent, useState } from "react";

export default function ForgotPasswordPage() {
  const [sent, setSent] = useState(false);
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    const form = new FormData(event.currentTarget);
    try {
      await fetch("/api/auth/password/forgot", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ email: form.get("email") }),
      });
    } finally {
      setBusy(false);
      setSent(true);
    }
  }

  return <AuthShell><section className="auth-card">
    <h1>Rivendos fjalëkalimin</h1>
    {sent ? <p className="auth-message" role="status">Nëse ky email ka një llogari, do të marrësh një lidhje për rivendosje brenda pak minutash. Lidhja vlen 1 orë.</p> :
      <form onSubmit={submit} aria-busy={busy}>
        <label>Email<input required name="email" type="email" autoComplete="email" /></label>
        <button className="button auth-submit" type="submit" disabled={busy}>{busy ? "Po dërgohet…" : "Dërgo lidhjen"}</button>
      </form>}
    <p className="auth-switch"><Link href="/login">Kthehu te kyçja</Link></p>
  </section></AuthShell>;
}
