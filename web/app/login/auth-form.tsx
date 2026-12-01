"use client";

import Link from "next/link";
import { FormEvent, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";

type OAuthProvider = "Google" | "Facebook" | "Apple";
type OAuthProviderStatus = Record<Lowercase<OAuthProvider>, boolean>;

const oauthProviders: OAuthProvider[] = ["Google", "Facebook", "Apple"];

export default function AuthForm({ oauthFailed, oauthLinkRequired = false, oauthMfaRequired = false, next, register = false }: { oauthFailed: boolean; oauthLinkRequired?: boolean; oauthMfaRequired?: boolean; next?: string | string[]; register?: boolean }) {
  const [mode, setMode] = useState<"login" | "register">(register ? "register" : "login");
  const [message, setMessage] = useState("");
  const [error, setError] = useState(oauthMfaRequired
    ? "Kjo llogari përdor verifikim me dy hapa. Hyr me email, fjalëkalim dhe kod."
    : oauthLinkRequired
    ? "Ky email ka tashmë një llogari ShopClass. Hyr me emailin dhe fjalëkalimin."
    : oauthFailed ? "Kyçja me ofruesin nuk u përfundua. Provo përsëri ose përdor emailin dhe fjalëkalimin." : "");
  const [busy, setBusy] = useState(false);
  const [mfaRequired, setMfaRequired] = useState(false);
  const [unverifiedEmail, setUnverifiedEmail] = useState("");
  const [oauthBusy, setOauthBusy] = useState<Lowercase<OAuthProvider> | null>(null);
  const [providerStatus, setProviderStatus] = useState<OAuthProviderStatus | null>(null);
  const submitInFlight = useRef(false);
  const router = useRouter();
  const nextPath = typeof next === "string" && next.startsWith("/") && !next.startsWith("//") ? next : "/account";
  const verificationHref = nextPath === "/account" ? "/verify" : `/verify?next=${encodeURIComponent(nextPath)}`;

  useEffect(() => {
    let active = true;
    fetch("/api/auth/oauth/providers", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("Could not load sign-in providers");
        return response.json() as Promise<OAuthProviderStatus>;
      })
      .then((status) => {
        if (active) setProviderStatus({
          google: status.google === true,
          facebook: status.facebook === true,
          apple: status.apple === true,
        });
      })
      .catch(() => {
        if (active) setProviderStatus({ google: false, facebook: false, apple: false });
      });

    return () => { active = false; };
  }, []);

  function oauthStartHref(provider: OAuthProvider) {
    const key = provider.toLowerCase() as Lowercase<OAuthProvider>;
    const query = new URLSearchParams();
    if (typeof next === "string" && next.startsWith("/") && !next.startsWith("//")) query.set("next", next);
    return `/api/auth/oauth/${key}/start${query.size ? `?${query}` : ""}`;
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitInFlight.current || oauthBusy !== null) return;
    submitInFlight.current = true;
    setBusy(true); setError(""); setMessage("");
    const form = new FormData(event.currentTarget);
    const body = mode === "login"
      ? { email: form.get("email"), password: form.get("password"), totpCode: form.get("totpCode") ?? "" }
      : { email: form.get("email"), password: form.get("password"), firstName: form.get("firstName"), lastName: form.get("lastName") };
    try {
      const response = await fetch(`/api/auth/${mode}`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
      const data: { error?: string; verificationToken?: string; mfaRequired?: boolean } = await response.json();
      if (!response.ok && data.mfaRequired) {
        setMfaRequired(true);
      }
      if (!response.ok && response.status === 403 && mode === "login") {
        setUnverifiedEmail(String(form.get("email") ?? ""));
      }
      if (!response.ok) {
        const localizedError = data.error === "invalid email or password"
          ? "Emaili ose fjalëkalimi nuk janë të saktë."
          : data.error === "email already registered"
            ? "Kjo adresë emaili është e regjistruar tashmë."
            : data.error === "verify your email before signing in"
              ? "Verifiko adresën e emailit para se të hyni."
              : data.error;
        setError(localizedError ?? "Diçka shkoi keq. Provo përsëri.");
        return;
      }
      if (mode === "login") {
        router.push(nextPath);
        router.refresh();
        return;
      }
      setMessage(data.verificationToken ? `Llogaria u krijua. Në zhvillim, kodi i verifikimit është: ${data.verificationToken}` : "Llogaria u krijua. Lidhja e verifikimit është vendosur në radhën e emailit.");
    } catch { setError("Nuk mund të lidhemi me shërbimin e llogarisë."); } finally {
      submitInFlight.current = false;
      setBusy(false);
    }
  }
  return (
    <section className="auth-card">
      <h1>{mode === "login" ? "Mirë se u ktheve" : "Krijo llogarinë tënde"}</h1>
      <p className="auth-lead">
        {mode === "login"
          ? "Hyr për të ndjekur porositë, kthimet dhe adresat e tua."
          : nextPath === "/seller"
            ? "Krijo llogarinë, verifiko emailin dhe pastaj plotëso aplikimin e biznesit."
            : "Ruaj të dhënat e tua dhe përfundo blerjet më shpejt."}
      </p>
      <div className="social-auth" role="group" aria-label={mode === "register" ? "Mënyra alternative për t'u regjistruar" : "Mënyra alternative për t'u kyçur"}>
        {oauthProviders.map((provider) => {
          const key = provider.toLowerCase() as Lowercase<OAuthProvider>;
          const enabled = providerStatus?.[key] === true;
          const status = oauthBusy === key ? "Duke hapur…" : providerStatus === null ? "Duke kontrolluar…" : enabled ? "Aktiv" : "Jo aktiv";
          return (
            enabled
              ? <a key={provider} href={oauthStartHref(provider)} onClick={() => setOauthBusy(key)}>
                  {mode === "register" ? "Regjistrohu" : "Vazhdo"} me {provider} <span>{status}</span>
                </a>
              : <button key={provider} type="button" disabled>
                  {mode === "register" ? "Regjistrohu" : "Vazhdo"} me {provider} <span>{status}</span>
                </button>
          );
        })}
      </div>
      {providerStatus && !Object.values(providerStatus).some(Boolean) && (
        <p className="social-auth-note">Kyçja me këto llogari nuk është aktivizuar ende.</p>
      )}
      <div className="auth-divider"><span>Ose</span></div>
      <form onSubmit={submit} aria-busy={busy || oauthBusy !== null}>
        <fieldset disabled={busy || oauthBusy !== null}>
          {mode === "register" && (
            <div className="field-grid two">
              <label>Emri<input required name="firstName" autoComplete="given-name" maxLength={100} /></label>
              <label>Mbiemri<input required name="lastName" autoComplete="family-name" maxLength={100} /></label>
            </div>
          )}
          <label>
            Email
            <input required name="email" type="email" autoComplete="email" />
          </label>
          <label>
            Fjalëkalimi
            <input
              required
              name="password"
              type="password"
              minLength={12}
              autoComplete={mode === "login" ? "current-password" : "new-password"}
            />
            <small>Përdor të paktën 12 karaktere.</small>
          </label>
          {mode === "login" && mfaRequired && <label>
            Kodi i autentikimit
            <input required name="totpCode" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} autoComplete="one-time-code" autoFocus />
            <small>Kodi 6-shifror nga aplikacioni i autentikimit.</small>
          </label>}
        </fieldset>
        {error && <p className="form-error" role="alert">{error}</p>}
        {message && <p className="auth-message" role="status">{message}</p>}
        {mode === "register" && <Link className="verify-link" href={verificationHref}>E ke kodin e verifikimit? Verifiko emailin</Link>}
        {mode === "login" && <Link className="verify-link" href="/forgot-password">Ke harruar fjalëkalimin?</Link>}
        {mode === "login" && unverifiedEmail && <button className="text-button" type="button" onClick={async () => {
          await fetch("/api/auth/verify-email/resend", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ email: unverifiedEmail }) });
          setMessage("Nëse llogaria ekziston dhe nuk është verifikuar, të dërguam një lidhje të re verifikimi.");
        }}>Dërgo sërish emailin e verifikimit</button>}
        {mode === "register" && <p className="auth-terms">Duke regjistruar një llogari, ju pranoni Termet dhe kushtet dhe Politikën e privatësisë <span aria-hidden="true">*</span></p>}
        {busy && <p className="auth-submit-status" role="status">Mos mbyll faqen derisa kërkesa të përfundojë.</p>}
        <button className="button auth-submit" type="submit" disabled={busy || oauthBusy !== null}>
          {busy ? "Duke përpunuar…" : mode === "login" ? "Kyçu në llogari" : "Krijo llogarinë"}
        </button>
      </form>
      <p className="auth-switch">
        {mode === "login" ? "Nuk posedoni llogari?" : "Posedoni një llogari?"}{" "}
        <button type="button" onClick={() => { setMode(mode === "login" ? "register" : "login"); setError(""); setMessage(""); }}>
          {mode === "login" ? "Regjistrohuni" : "Kyçuni"}
        </button>
      </p>
    </section>
  );
}
