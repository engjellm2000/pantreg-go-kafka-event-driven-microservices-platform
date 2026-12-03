"use client";

import { AlertCircle, CheckCircle2, Download, ShieldAlert, ShieldCheck, Smartphone, Trash2 } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Alert, Badge, Field, Input } from "@/components/ui/primitives";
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

  const card = "rounded-lg border border-line p-5";
  const cardTitle = (icon: React.ReactNode, title: string, badge?: React.ReactNode) => (
    <div className="flex flex-wrap items-center gap-3">
      <span className="grid size-10 place-items-center rounded-full bg-brand-50 text-brand-700 [&_svg]:size-5" aria-hidden="true">{icon}</span>
      <h3 className="text-[15.5px] font-semibold text-ink">{title}</h3>
      {badge}
    </div>
  );

  return <>
    <div className="panel-title">
      <div>
        <h2>Siguria dhe privatësia</h2>
        <p className="account-panel-lead">Mbro llogarinë dhe menaxho të dhënat që ruajmë për ty.</p>
      </div>
    </div>
    <div className="space-y-4">
      {message && <Alert tone="success" role="status"><CheckCircle2 aria-hidden="true" />{message}</Alert>}
      {error && <Alert tone="danger" role="alert"><AlertCircle aria-hidden="true" />{error}</Alert>}
      {me?.mfaRequired && (
        <Alert tone="warning"><ShieldAlert aria-hidden="true" />Llogaria jote ka të drejta administratori. Aktivizo verifikimin me dy hapa për t&apos;i përdorur ato.</Alert>
      )}

      <section className={card} aria-label="Verifikimi me dy hapa">
        {cardTitle(<Smartphone />, "Verifikimi me dy hapa", me?.mfaEnabled
          ? <Badge tone="success">Aktiv</Badge>
          : <Badge tone="neutral">Jo aktiv</Badge>)}
        <div className="mt-4 text-[14px] text-ink-soft">
          {me?.mfaEnabled ? (
            <form onSubmit={disable} aria-busy={busy} className="space-y-3">
              <p>Kyçja kërkon kodin 6-shifror nga aplikacioni i autentikimit.</p>
              <Field label="Kodi aktual për ta çaktivizuar" htmlFor="mfa-disable-code" className="max-w-xs">
                <Input id="mfa-disable-code" name="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} required autoComplete="one-time-code" className="font-mono tracking-[0.3em]" />
              </Field>
              <Button type="submit" variant="danger-outline" disabled={busy}>Çaktivizo</Button>
            </form>
          ) : setup ? (
            <form onSubmit={enable} aria-busy={busy} className="space-y-4">
              <ol className="list-decimal space-y-1 pl-5">
                <li>Hap aplikacionin e autentikimit (p.sh. Google Authenticator ose Microsoft Authenticator).</li>
                <li>Shto llogarinë me çelësin më poshtë ose me lidhjen e drejtpërdrejtë.</li>
                <li>Shkruaj kodin 6-shifror që shfaq aplikacioni.</li>
              </ol>
              <div className="rounded-md border border-dashed border-line-strong bg-canvas px-4 py-3">
                <p className="text-[12.5px] text-muted">Çelësi sekret</p>
                <code className="mt-0.5 block break-all font-mono text-[14px] font-semibold text-ink">{setup.secret}</code>
              </div>
              <a className="inline-flex items-center gap-1 text-[13.5px] font-semibold text-brand-700 hover:underline" href={setup.otpauthUrl}>
                Hape në aplikacionin e autentikimit
              </a>
              <Field label="Kodi 6-shifror" htmlFor="mfa-enable-code" className="max-w-xs">
                <Input id="mfa-enable-code" name="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} required autoComplete="one-time-code" className="font-mono tracking-[0.3em]" />
              </Field>
              <Button type="submit" variant="primary" disabled={busy}>Aktivizo</Button>
            </form>
          ) : (
            <div className="space-y-3">
              <p>Shto një shtresë mbrojtjeje: pas fjalëkalimit, kyçja kërkon edhe një kod nga telefoni yt.</p>
              <Button variant="primary" disabled={busy} onClick={() => void startSetup()}>
                <ShieldCheck aria-hidden="true" /> Aktivizo verifikimin me dy hapa
              </Button>
            </div>
          )}
        </div>
      </section>

      <section className={card} aria-label="Të dhënat e tua">
        {cardTitle(<Download />, "Të dhënat e tua")}
        <p className="mt-3 text-[14px] text-ink-soft">Shkarko një kopje të të dhënave personale që ruajmë për llogarinë tënde, në format JSON.</p>
        <Button variant="secondary" className="mt-4" onClick={() => void downloadExport()}>
          <Download aria-hidden="true" /> Shkarko të dhënat (JSON)
        </Button>
      </section>

      <section className="rounded-lg border border-danger-600/30 bg-danger-50/40 p-5" aria-label="Fshi llogarinë">
        <div className="flex items-center gap-3">
          <span className="grid size-10 place-items-center rounded-full bg-danger-50 text-danger-600" aria-hidden="true"><Trash2 className="size-5" /></span>
          <h3 className="text-[15.5px] font-semibold text-ink">Fshi llogarinë</h3>
        </div>
        <form onSubmit={remove} aria-busy={busy} className="mt-3 space-y-4">
          <p className="text-[14px] text-ink-soft">Të dhënat personale fshihen. Porositë dhe faturat ruhen sipas detyrimeve ligjore, por nuk lidhen më me ty. Ky veprim nuk kthehet mbrapsht.</p>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Fjalëkalimi" htmlFor="delete-password" hint="Nëse ke vendosur një.">
              <Input id="delete-password" name="password" type="password" autoComplete="current-password" />
            </Field>
            <Field label="Shkruaj DELETE për të konfirmuar" htmlFor="delete-confirm">
              <Input id="delete-confirm" name="confirm" required autoComplete="off" className="font-mono" />
            </Field>
          </div>
          <Button type="submit" variant="danger" disabled={busy}>Fshi llogarinë përgjithmonë</Button>
        </form>
      </section>
    </div>
  </>;
}
