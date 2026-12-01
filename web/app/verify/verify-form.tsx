"use client";

import Link from "next/link";
import { FormEvent, useRef, useState } from "react";

export default function VerifyForm({ next }: { next?: string }) {
  const [error, setError] = useState("");
  const [complete, setComplete] = useState(false);
  const [busy, setBusy] = useState(false);
  const submitInFlight = useRef(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitInFlight.current) return;
    submitInFlight.current = true;
    setBusy(true);
    setError("");
    try {
      const token = new FormData(event.currentTarget).get("token");
      const response = await fetch("/api/auth/verify-email", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ token }),
      });
      if (response.ok) {
        setComplete(true);
        return;
      }
      const data: { error?: string } = await response.json().catch(() => ({}));
      setError(data.error ?? "Nuk mund ta verifikojmë emailin.");
    } catch {
      setError("Nuk u lidhëm me shërbimin e verifikimit. Provo përsëri.");
    } finally {
      submitInFlight.current = false;
      setBusy(false);
    }
  }
  return (
    <section className="auth-card">
      <h1>{complete ? "Emaili u verifikua" : "Verifiko emailin"}</h1>
      {complete ? (
        <>
          <p className="auth-lead">Tani mund të hysh në llogari dhe të ndjekësh porositë e tua.</p>
          <Link className="button auth-submit" href={next ? `/login?next=${encodeURIComponent(next)}` : "/login"}>Hyr në llogari</Link>
        </>
      ) : (
        <>
          <p className="auth-lead">Hape lidhjen në emailin tënd ose fut kodin e verifikimit këtu.</p>
          <form onSubmit={submit} aria-busy={busy}>
            <fieldset disabled={busy}>
              <label>
                Kodi i verifikimit
                <input required name="token" autoComplete="one-time-code" />
              </label>
            </fieldset>
            {error && <p className="form-error" role="alert">{error}</p>}
            {busy && <p className="auth-submit-status" role="status">Po kontrollojmë kodin…</p>}
            <button className="button auth-submit" type="submit" disabled={busy}>
              {busy ? "Po verifikohet…" : "Verifiko emailin"}
            </button>
          </form>
        </>
      )}
    </section>
  );
}
