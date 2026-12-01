"use client";

import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";

type Me = { email: string; mfaEnabled?: boolean; mfaRequired?: boolean };

/** Two-step verification, data export and account deletion. */
export function SecurityPanel() {
  const router = useRouter();
  const [me, setMe] = useState<Me | null>(null);
  const [setup, setSetup] = useState<{ secret: string; otpauthUrl: string } | null>(null);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function load() {
    const response = await fetch("/api/auth/me", { cache: "no-store" });
    if (response.ok) setMe(await response.json());
  }
  useEffect(() => { queueMicrotask(() => { void load(); }); }, []);

  async function call(path: string, body: unknown) {
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const response = await fetch(`/api/auth/${path}`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(body ?? {}),
      });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(data.error ?? "Veprimi dështoi.");
      return data;
    } finally {
      setBusy(false);
    }
  }

  async function startSetup() {
    try { setSetup(await call("mfa/setup", {})); } catch (cause) { setError(cause instanceof Error ? cause.message : "Veprimi dështoi."); }
  }

  async function enable(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const code = String(new FormData(event.currentTarget).get("code") ?? "");
    try {
      await call("mfa/enable", { code });
      setSetup(null);
      setMessage("Verifikimi me dy hapa u aktivizua.");
      await load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Kodi nuk u pranua."); }
  }

  async function disable(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const code = String(new FormData(event.currentTarget).get("code") ?? "");
    try {
      await call("mfa/disable", { code });
      setMessage("Verifikimi me dy hapa u çaktivizua.");
      await load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Kodi nuk u pranua."); }
  }

  async function downloadExport() {
    const response = await fetch("/api/auth/export", { cache: "no-store" });
    if (!response.ok) {
      setError("Eksporti nuk u krijua.");
      return;
    }
    const url = URL.createObjectURL(await response.blob());
    const link = document.createElement("a");
    link.href = url;
    link.download = "shopclass-account-export.json";
    link.click();
    URL.revokeObjectURL(url);
  }

  async function remove(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    if (String(form.get("confirm")) !== "DELETE") {
      setError("Shkruaj DELETE për të konfirmuar.");
      return;
    }
    try {
      await call("account/delete", { confirm: "DELETE", password: form.get("password") ?? "" });
      router.push("/");
      router.refresh();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Llogaria nuk u fshi."); }
  }

  return <>
    <div className="panel-title"><h2>Siguria dhe privatësia</h2></div>
    {message && <p className="auth-message" role="status">{message}</p>}
    {error && <p className="form-error" role="alert">{error}</p>}
    {me?.mfaRequired && <p className="form-error">Llogaria jote ka të drejta administratori. Aktivizo verifikimin me dy hapa për t&apos;i përdorur ato.</p>}

    <h3>Verifikimi me dy hapa</h3>
    {me?.mfaEnabled ? <form onSubmit={disable} aria-busy={busy}>
      <p>Aktiv. Kyçja kërkon kodin nga aplikacioni i autentikimit.</p>
      <label>Kodi aktual për ta çaktivizuar<input name="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} required /></label>
      <button className="outline-button" type="submit" disabled={busy}>Çaktivizo</button>
    </form> : setup ? <form onSubmit={enable} aria-busy={busy}>
      <p>Shto këtë llogari në aplikacionin e autentikimit (p.sh. Google Authenticator) me çelësin:</p>
      <p><code>{setup.secret}</code></p>
      <p><a href={setup.otpauthUrl}>Hape në aplikacionin e autentikimit</a></p>
      <label>Kodi 6-shifror<input name="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} required autoComplete="one-time-code" /></label>
      <button className="button" type="submit" disabled={busy}>Aktivizo</button>
    </form> : <button className="outline-button" type="button" disabled={busy} onClick={() => void startSetup()}>Aktivizo verifikimin me dy hapa</button>}

    <h3>Të dhënat e tua</h3>
    <p>Shkarko të dhënat personale që ruajmë për llogarinë tënde.</p>
    <button className="outline-button" type="button" onClick={() => void downloadExport()}>Shkarko të dhënat (JSON)</button>

    <h3>Fshi llogarinë</h3>
    <form onSubmit={remove} aria-busy={busy}>
      <p>Të dhënat personale fshihen. Porositë dhe faturat ruhen sipas detyrimeve ligjore, por nuk lidhen më me ty.</p>
      <label>Fjalëkalimi (nëse ke vendosur një)<input name="password" type="password" autoComplete="current-password" /></label>
      <label>Shkruaj DELETE për të konfirmuar<input name="confirm" required /></label>
      <button className="text-button" type="submit" disabled={busy}>Fshi llogarinë përgjithmonë</button>
    </form>
  </>;
}
