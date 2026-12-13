"use client";

import Link from "next/link";
import { FormEvent, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowRight, Check, ChevronLeft } from "@/components/icons";

type OAuthProvider = "google" | "facebook" | "apple";
type OAuthProviderStatus = Record<OAuthProvider, boolean>;
/** What the identity service said about the email: see /v1/auth/lookup. */
type LookupResult = { account: "none" | "password" | "oauth"; providers?: string[] };
type Step = "email" | "password" | "mfa" | "register" | "oauth" | "created";

const providerNames: Record<OAuthProvider, string> = { google: "Google", facebook: "Facebook", apple: "Apple" };
const minPasswordLength = 12;

function GoogleMark() {
  return (
    <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
      <path fill="#4285F4" d="M23.5 12.3c0-.8-.1-1.6-.2-2.3H12v4.4h6.5a5.6 5.6 0 0 1-2.4 3.6v3h3.9c2.2-2.1 3.5-5.1 3.5-8.7z" />
      <path fill="#34A853" d="M12 24c3.2 0 6-1.1 7.9-2.9l-3.9-3c-1 .7-2.4 1.2-4 1.2-3.1 0-5.7-2.1-6.6-4.9h-4v3.1A12 12 0 0 0 12 24z" />
      <path fill="#FBBC05" d="M5.4 14.4a7.2 7.2 0 0 1 0-4.6V6.7h-4a12 12 0 0 0 0 10.8z" />
      <path fill="#EA4335" d="M12 4.8c1.7 0 3.3.6 4.6 1.8l3.4-3.4A12 12 0 0 0 1.4 6.7l4 3.1C6.3 6.9 8.9 4.8 12 4.8z" />
    </svg>
  );
}

function PasswordField({ autoComplete, onChange, autoFocus }: { autoComplete: string; onChange?: (value: string) => void; autoFocus?: boolean }) {
  const [shown, setShown] = useState(false);
  return (
    <label>
      Fjalëkalimi
      <span className="password-field">
        <input
          required
          name="password"
          type={shown ? "text" : "password"}
          minLength={minPasswordLength}
          autoComplete={autoComplete}
          autoFocus={autoFocus}
          onChange={onChange ? (event) => onChange(event.target.value) : undefined}
        />
        <button type="button" className="password-toggle" aria-pressed={shown} onClick={() => setShown(!shown)}>
          {shown ? "Fshih" : "Shfaq"}
          <span className="sr-only"> fjalëkalimin</span>
        </button>
      </span>
    </label>
  );
}

function localizedError(error: string | undefined) {
  if (error === "invalid email or password") return "Emaili ose fjalëkalimi nuk janë të saktë.";
  if (error === "email already registered") return "Kjo adresë emaili është e regjistruar tashmë.";
  if (error === "verify your email before signing in") return "Verifiko adresën e emailit para se të hysh.";
  return error ?? "Diçka shkoi keq. Provo përsëri.";
}

/**
 * One sign-in and sign-up form that starts with the email: the identity
 * service says whether the address has an account, and the form continues
 * with the password, the two-step code, the short sign-up form or the
 * provider the account was made with.
 */
export default function AuthForm({ oauthFailed, oauthLinkRequired = false, oauthMfaRequired = false, next, register = false }: { oauthFailed: boolean; oauthLinkRequired?: boolean; oauthMfaRequired?: boolean; next?: string | string[]; register?: boolean }) {
  const [step, setStep] = useState<Step>("email");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [lookup, setLookup] = useState<LookupResult | null>(null);
  const [notice, setNotice] = useState(oauthMfaRequired
    ? "Kjo llogari përdor verifikim me dy hapa. Hyr me email, fjalëkalim dhe kod."
    : oauthLinkRequired
    ? "Ky email ka tashmë një llogari Pantreg. Hyr me emailin dhe fjalëkalimin."
    : "");
  const [error, setError] = useState(oauthFailed ? "Kyçja me ofruesin nuk u përfundua. Provo përsëri ose përdor emailin." : "");
  const [message, setMessage] = useState("");
  const [devToken, setDevToken] = useState("");
  const [unverified, setUnverified] = useState(false);
  const [busy, setBusy] = useState(false);
  const [oauthBusy, setOauthBusy] = useState<OAuthProvider | null>(null);
  const [providers, setProviders] = useState<OAuthProviderStatus | null>(null);
  const inFlight = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const router = useRouter();
  const nextPath = typeof next === "string" && next.startsWith("/") && !next.startsWith("//") ? next : "/account";
  const sellerSignUp = nextPath === "/seller";

  useEffect(() => {
    let active = true;
    fetch("/api/auth/oauth/providers", { cache: "no-store" })
      .then((response) => response.ok ? response.json() as Promise<Partial<OAuthProviderStatus>> : Promise.reject())
      .then((status) => {
        if (active) setProviders({ google: status.google === true, facebook: status.facebook === true, apple: status.apple === true });
      })
      .catch(() => { if (active) setProviders({ google: false, facebook: false, apple: false }); });
    return () => { active = false; };
  }, []);

  // Each step moves focus to its first field (its label names the step's
  // purpose); a step without fields focuses its heading instead.
  const firstRender = useRef(true);
  useEffect(() => {
    if (firstRender.current) { firstRender.current = false; return; }
    const field = heading.current?.parentElement?.querySelector<HTMLElement>("input:not([hidden]):not([type=checkbox])");
    (field ?? heading.current)?.focus();
  }, [step]);

  function goTo(nextStep: Step) {
    setError(""); setMessage(""); setNotice(""); setUnverified(false);
    setStep(nextStep);
  }

  function oauthHref(provider: OAuthProvider) {
    const query = new URLSearchParams();
    if (typeof next === "string" && next.startsWith("/") && !next.startsWith("//")) query.set("next", next);
    return `/api/auth/oauth/${provider}/start${query.size ? `?${query}` : ""}`;
  }

  async function run(work: () => Promise<void>) {
    if (inFlight.current || oauthBusy !== null) return;
    inFlight.current = true;
    setBusy(true); setError(""); setMessage("");
    try { await work(); } catch { setError("Nuk mund të lidhemi me shërbimin e llogarisë. Provo përsëri."); } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  function submitEmail(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const value = String(new FormData(event.currentTarget).get("email") ?? "").trim();
    void run(async () => {
      const response = await fetch("/api/auth/lookup", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ email: value }) });
      const data: LookupResult & { error?: string } = await response.json().catch(() => ({ account: "none" }));
      if (!response.ok) { setError(response.status === 429 ? "Shumë përpjekje. Prit pak dhe provo përsëri." : localizedError(data.error)); return; }
      setEmail(value);
      setLookup(data);
      goTo(data.account === "password" ? "password" : data.account === "oauth" ? "oauth" : "register");
      if (data.account === "password" && register) setNotice("Ky email ka tashmë një llogari. Hyr me fjalëkalimin tënd.");
    });
  }

  function signIn(totpCode = "") {
    return run(async () => {
      const response = await fetch("/api/auth/login", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ email, password, totpCode }) });
      const data: { error?: string; mfaRequired?: boolean } = await response.json().catch(() => ({}));
      if (!response.ok) {
        if (data.mfaRequired && step !== "mfa") { goTo("mfa"); return; }
        if (response.status === 403) setUnverified(true);
        setError(response.status === 429 ? "Shumë përpjekje. Prit pak dhe provo përsëri." : localizedError(data.error));
        return;
      }
      router.push(nextPath);
      router.refresh();
    });
  }

  function submitPassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void signIn();
  }

  function submitCode(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void signIn(String(new FormData(event.currentTarget).get("totpCode") ?? ""));
  }

  function submitRegister(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    void run(async () => {
      const response = await fetch("/api/auth/register", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ email, password: form.get("password"), firstName: form.get("firstName"), lastName: form.get("lastName"), offersOptIn: form.get("offersOptIn") === "on" }),
      });
      const data: { error?: string; verificationToken?: string } = await response.json().catch(() => ({}));
      if (!response.ok) { setError(response.status === 429 ? "Shumë përpjekje. Prit pak dhe provo përsëri." : localizedError(data.error)); return; }
      setDevToken(data.verificationToken ?? "");
      goTo("created");
    });
  }

  async function resendVerification() {
    await fetch("/api/auth/verify-email/resend", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ email }) }).catch(() => undefined);
    setMessage("Nëse llogaria nuk është verifikuar ende, të dërguam një lidhje të re verifikimi.");
  }

  const enabledProviders = providers ? (Object.keys(providerNames) as OAuthProvider[]).filter((key) => providers[key]) : [];
  const verifyHref = nextPath === "/account" ? "/verify" : `/verify?next=${encodeURIComponent(nextPath)}`;
  const disabled = busy || oauthBusy !== null;

  const emailChip = (
    <div className="auth-email-chip">
      <span>{email}</span>
      <button type="button" className="text-button" onClick={() => { setPassword(""); goTo("email"); }}>Ndrysho</button>
    </div>
  );

  const feedback = (
    <>
      {notice && <p className="auth-submit-status" role="status">{notice}</p>}
      {error && <p className="form-error" role="alert">{error}</p>}
      {message && <p className="auth-message" role="status">{message}</p>}
    </>
  );

  const titles: Record<Step, string> = {
    email: register ? "Krijo llogarinë tënde" : "Hyr ose krijo llogari",
    password: "Mirë se u ktheve",
    mfa: "Verifikimi me dy hapa",
    register: "Je i ri në Pantreg?",
    oauth: "Vazhdo me llogarinë tënde",
    created: "Shiko emailin tënd",
  };
  const leads: Record<Step, string> = {
    email: sellerSignUp
      ? "Me një llogari Pantreg plotëson aplikimin e biznesit dhe ndjek miratimin."
      : "Shkruaj emailin. Nëse ke llogari, të kërkojmë fjalëkalimin; nëse jo, e krijon në një minutë.",
    password: "Shkruaj fjalëkalimin për këtë email.",
    mfa: "Hap aplikacionin e autentikimit dhe shkruaj kodin 6-shifror.",
    register: "Nuk gjetëm llogari me këtë email. Krijoje tani: duhen vetëm emri dhe një fjalëkalim.",
    oauth: "",
    created: "",
  };

  return (
    <section className="auth-card" aria-labelledby="auth-title">
      {step !== "email" && step !== "created" && (
        <button type="button" className="auth-back" onClick={() => { setPassword(""); goTo(step === "mfa" ? "password" : "email"); }}>
          <ChevronLeft aria-hidden="true" /> Kthehu
        </button>
      )}
      <h1 id="auth-title" ref={heading} tabIndex={-1}>{titles[step]}</h1>
      {leads[step] && <p className="auth-lead">{leads[step]}</p>}

      {step === "email" && (
        <>
          {enabledProviders.length > 0 && (
            <>
              <div className="social-auth" role="group" aria-label="Hyr me një llogari tjetër">
                {enabledProviders.map((key) => (
                  <a key={key} href={oauthHref(key)} aria-disabled={disabled} onClick={(event) => { if (disabled) { event.preventDefault(); return; } setOauthBusy(key); }}>
                    {key === "google" && <GoogleMark />}
                    {oauthBusy === key ? "Po hapet…" : `Vazhdo me ${providerNames[key]}`}
                  </a>
                ))}
              </div>
              <div className="auth-divider"><span>ose me email</span></div>
            </>
          )}
          <form onSubmit={submitEmail} aria-busy={busy}>
            <fieldset disabled={disabled}>
              <label>
                Email
                <input required name="email" type="email" autoComplete="username email" inputMode="email" defaultValue={email} autoFocus />
              </label>
            </fieldset>
            {feedback}
            <button className="button auth-submit" type="submit" disabled={disabled}>
              {busy ? "Po kontrollojmë…" : <>Vazhdo <ArrowRight aria-hidden="true" /></>}
            </button>
          </form>
        </>
      )}

      {step === "password" && (
        <form onSubmit={submitPassword} aria-busy={busy}>
          {emailChip}
          {/* For password managers: the address this password belongs to. */}
          <input type="email" name="email" autoComplete="username" value={email} readOnly hidden />
          <fieldset disabled={disabled}>
            <PasswordField autoComplete="current-password" onChange={setPassword} autoFocus />
          </fieldset>
          {feedback}
          {unverified && <button className="text-button" type="button" onClick={resendVerification}>Dërgo sërish emailin e verifikimit</button>}
          <button className="button auth-submit" type="submit" disabled={disabled}>{busy ? "Po hyjmë…" : "Hyr"}</button>
          <Link className="verify-link" href="/forgot-password">Ke harruar fjalëkalimin?</Link>
        </form>
      )}

      {step === "mfa" && (
        <form onSubmit={submitCode} aria-busy={busy}>
          {emailChip}
          <fieldset disabled={disabled}>
            <label>
              Kodi i autentikimit
              <input className="auth-code" required name="totpCode" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} autoComplete="one-time-code" autoFocus />
            </label>
          </fieldset>
          {feedback}
          <button className="button auth-submit" type="submit" disabled={disabled}>{busy ? "Po kontrollojmë…" : "Konfirmo dhe hyr"}</button>
        </form>
      )}

      {step === "register" && (
        <form onSubmit={submitRegister} aria-busy={busy}>
          {emailChip}
          <input type="email" name="email" autoComplete="username" value={email} readOnly hidden />
          <fieldset disabled={disabled}>
            <div className="field-grid two">
              <label>Emri<input required name="firstName" autoComplete="given-name" maxLength={100} autoFocus /></label>
              <label>Mbiemri<input required name="lastName" autoComplete="family-name" maxLength={100} /></label>
            </div>
            <PasswordField autoComplete="new-password" onChange={setNewPassword} />
            <p className={`password-rule${newPassword.length >= minPasswordLength ? " met" : ""}`}>
              <Check aria-hidden="true" /> Të paktën {minPasswordLength} karaktere
              <span className="sr-only">{newPassword.length >= minPasswordLength ? ": plotësuar" : ""}</span>
            </p>
            <label className="checkbox-row">
              <input type="checkbox" name="offersOptIn" />
              <span>Më dërgo oferta me email: ulje për produktet që ruaj, kujtesa për shportën dhe kuponin e porosisë së parë. Mund ta ndryshosh kurdo.</span>
            </label>
          </fieldset>
          {feedback}
          <button className="button auth-submit" type="submit" disabled={disabled}>{busy ? "Po krijohet…" : "Krijo llogarinë"}</button>
          <p className="auth-terms">Duke krijuar llogarinë pranon <Link href="/kushtet" target="_blank">Kushtet e përdorimit<span className="sr-only"> (hapet në skedë të re)</span></Link> dhe <Link href="/privatesia" target="_blank">Politikën e privatësisë<span className="sr-only"> (hapet në skedë të re)</span></Link> të Pantreg.</p>
        </form>
      )}

      {step === "oauth" && (
        <div className="auth-stack">
          {emailChip}
          <p className="auth-lead">
            Këtë llogari e krijove me {(lookup?.providers ?? []).map((key) => providerNames[key as OAuthProvider] ?? key).join(" ose ")}. Vazhdo me të, ose vendos një fjalëkalim përmes emailit.
          </p>
          <div className="social-auth">
            {(lookup?.providers ?? []).filter((key): key is OAuthProvider => key in providerNames && providers?.[key as OAuthProvider] === true).map((key) => (
              <a key={key} href={oauthHref(key)} onClick={() => setOauthBusy(key)}>
                {key === "google" && <GoogleMark />}
                {oauthBusy === key ? "Po hapet…" : `Vazhdo me ${providerNames[key]}`}
              </a>
            ))}
          </div>
          <Link className="verify-link" href="/forgot-password">Vendos një fjalëkalim</Link>
        </div>
      )}

      {step === "created" && (
        <div className="auth-stack">
          <p className="auth-lead">
            Të dërguam një lidhje verifikimi te <strong>{email}</strong>. Hape për ta aktivizuar llogarinë, pastaj hyr.
          </p>
          {devToken && <p className="auth-submit-status" role="status">Në zhvillim, kodi i verifikimit është: {devToken}</p>}
          {message && <p className="auth-message" role="status">{message}</p>}
          <Link className="button auth-submit" href={verifyHref}>Kam një kod verifikimi</Link>
          <button className="text-button" type="button" onClick={resendVerification}>Nuk erdhi? Dërgoje sërish</button>
        </div>
      )}
    </section>
  );
}
