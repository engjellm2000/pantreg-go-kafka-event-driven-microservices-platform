// Sign-in for the screenshot scripts: a disposable customer, or with "admin"
// a local ADMIN who is also an approved seller (see ui-screenshots.mjs).
import { resolve } from "node:path";
import business from "../app/business.json" with { type: "json" };

const signInScript = (firstName) => `(async () => {
  const rnd = crypto.randomUUID().replace(/-/g, "");
  const email = "ui-shots-" + rnd.slice(0, 10) + "@example.test";
  const password = "UiShots!" + rnd;
  const post = (path, body) => fetch("/api/auth/" + path, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
  const registered = await (await post("register", { email, password, firstName: "${firstName}", lastName: "Krasniqi" })).json();
  if (!registered.verificationToken) return { error: "no verification token (IDENTITY_DEV_EXPOSE_TOKENS?)" };
  await post("verify-email", { token: registered.verificationToken });
  window.__shots = { email, password };
  return { status: (await post("login", { email, password })).status, email };
})()`;

// RFC 6238 TOTP evaluated in the page, so the secret never leaves the browser.
const totpScript = `window.__totp = async (secret) => {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = ""; for (const c of secret.replace(/=+$/, "").toUpperCase()) bits += alphabet.indexOf(c).toString(2).padStart(5, "0");
  const bytes = new Uint8Array(Math.floor(bits.length / 8)); for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(bits.slice(i * 8, i * 8 + 8), 2);
  let counter = Math.floor(Date.now() / 30000); const message = new Uint8Array(8);
  for (let i = 7; i >= 0; i--) { message[i] = counter & 0xff; counter = Math.floor(counter / 256); }
  const key = await crypto.subtle.importKey("raw", bytes, { name: "HMAC", hash: "SHA-1" }, false, ["sign"]);
  const hash = new Uint8Array(await crypto.subtle.sign("HMAC", key, message)); const offset = hash[19] & 15;
  return String((((hash[offset] & 127) << 24) | (hash[offset + 1] << 16) | (hash[offset + 2] << 8) | hash[offset + 3]) % 1e6).padStart(6, "0");
}`;

/**
 * Signs the browser in on base. mode: "1" (customer) or "admin". In admin
 * mode it returns the approved seller's id: pass the result to cleanUp() when
 * done, or a "Dyqani Demo" shop stays in the public directory.
 */
export async function signIn({ evaluate, go }, base, mode) {
  await go(`${base}/login`);
  const admin = mode === "admin";
  const result = await evaluate(signInScript(admin ? "Admin" : "Arta"));
  console.log(`sign-in: ${result.status ?? result.error}`);
  if (admin && result.email) {
    // Local-only: grant ADMIN the way tests/compose-smoke.ps1 does, then enrol TOTP,
    // sign in again with a fresh code and approve this account as a seller.
    const sql = `INSERT INTO user_roles(user_id,role_name) SELECT id,'ADMIN' FROM users WHERE email='${result.email}' ON CONFLICT DO NOTHING`;
    const { execFileSync } = await import("node:child_process");
    execFileSync("docker", ["compose", "exec", "-T", "identity-db", "psql", "-v", "ON_ERROR_STOP=1", "-U", "identity", "-d", "identity", "-c", sql], { cwd: resolve(import.meta.dirname, "../.."), stdio: "ignore" });
    await evaluate(totpScript);
    const enrolled = await evaluate(`(async () => {
      const post = (path, body) => fetch("/api/auth/" + path, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
      await post("login", window.__shots);
      const setup = await (await post("mfa/setup", {})).json();
      const enabled = await post("mfa/enable", { code: await window.__totp(setup.secret) });
      window.__shots.secret = setup.secret;
      await post("logout", {});
      // A TOTP code is accepted once; wait for the next 30-second window.
      await new Promise((r) => setTimeout(r, 30000 - (Date.now() % 30000) + 1000));
      const login = await post("login", { ...window.__shots, totpCode: await window.__totp(setup.secret) });
      const application = await (await fetch("/api/seller/applications", { method: "POST", headers: { "content-type": "application/json" },
        body: JSON.stringify({ legalName: "UI Shots Shop LLC", storeName: "Dyqani Demo", taxNumber: "81" + Date.now().toString().slice(-7), businessAddress: "Rruga Demo 1, Prishtinë", contactEmail: window.__shots.email,
          termsVersion: ${JSON.stringify(business.sellerTerms.version)} }) })).json();
      const approved = await fetch("/api/admin/sellers/" + application.id + "/approve", { method: "POST" });
      return { status: [enabled.status, login.status, approved.status].join("/"), sellerId: application.id };
    })()`);
    console.log(`admin mfa/login/seller-approve: ${enrolled.status}`);
    return { sellerId: enrolled.sellerId };
  }
  return {};
}

/** Suspends the seller signIn() approved, taking it out of the directory again. */
export async function cleanUp({ evaluate, go }, base, signedIn) {
  if (!signedIn?.sellerId) return;
  await go(`${base}/login`);
  const status = await evaluate(`fetch("/api/admin/sellers/${signedIn.sellerId}/suspend", { method: "POST" }).then((r) => r.status)`);
  console.log(`seller cleanup: ${status}`);
}
