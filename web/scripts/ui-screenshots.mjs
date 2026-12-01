#!/usr/bin/env node
// Full-page storefront screenshots at desktop (1440px) and mobile (390px, touch
// emulation) widths, driven over the Chrome DevTools Protocol. No npm packages:
// Node 22+ provides fetch and WebSocket.
//
// usage: node scripts/ui-screenshots.mjs <out-dir> [base-url]
// env:   CHROME=<path to chrome>     SHOTS_SIGN_IN=1 registers a disposable
//        customer (needs IDENTITY_DEV_EXPOSE_TOKENS=true) so account pages render;
//        SHOTS_SIGN_IN=admin also grants the local ADMIN role (docker compose,
//        like tests/compose-smoke.ps1), enrols TOTP and approves it as a seller.
//        SHOTS_PAGES=name=/path,name2=/path2 overrides the page list.
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const outDir = resolve(process.argv[2] ?? "screenshots");
const base = (process.argv[3] ?? "http://localhost:3000").replace(/\/$/, "");
const chromePath = process.env.CHROME ?? "C:/Program Files/Google/Chrome/Application/chrome.exe";
const defaultPages = [
  ["home", "/"],
  ["search", "/search?q=apple"],
  ["category", "/search?category=Teknologji"],
  ["product", "/products/samsung-ue55u8092huxxh"],
  ["cart", "/cart"],
  ["checkout", "/checkout"],
  ["track", "/orders/track"],
  ["login", "/login"],
  ["merchants", "/merchants"],
  ["account", "/account"],
];
const pages = process.env.SHOTS_PAGES
  ? process.env.SHOTS_PAGES.split(",").map((entry) => entry.split("="))
  : defaultPages;
const viewports = [
  { name: "desktop", width: 1440, height: 900, mobile: false, scale: 1 },
  { name: "mobile", width: 390, height: 844, mobile: true, scale: 2 },
];

const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
mkdirSync(outDir, { recursive: true });
const profile = mkdtempSync(join(tmpdir(), "shopclass-cdp-"));
const port = 9300 + Math.floor(Math.random() * 500);
const chrome = spawn(chromePath, [
  "--headless=new", "--disable-gpu", "--hide-scrollbars", "--no-first-run",
  `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`, "about:blank",
], { stdio: "ignore" });

async function target() {
  for (let attempt = 0; attempt < 50; attempt++) {
    try {
      const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
      const page = list.find((entry) => entry.type === "page");
      if (page) return page.webSocketDebuggerUrl;
    } catch { /* Chrome still starting */ }
    await sleep(200);
  }
  throw new Error("Chrome did not expose a debugging target");
}

const socket = new WebSocket(await target());
await new Promise((ready) => socket.addEventListener("open", ready, { once: true }));
let nextId = 0;
const pending = new Map();
const listeners = new Set();
socket.addEventListener("message", (event) => {
  const message = JSON.parse(event.data);
  if (message.id && pending.has(message.id)) {
    const { resolve: done, reject } = pending.get(message.id);
    pending.delete(message.id);
    if (message.error) reject(new Error(message.error.message));
    else done(message.result);
  } else if (message.method) {
    for (const listener of listeners) listener(message);
  }
});
const send = (method, params = {}) => new Promise((done, reject) => {
  const id = ++nextId;
  pending.set(id, { resolve: done, reject });
  socket.send(JSON.stringify({ id, method, params }));
});
const waitFor = (method, timeout = 30_000) => new Promise((done) => {
  const timer = setTimeout(() => { listeners.delete(listener); done(null); }, timeout);
  const listener = (message) => {
    if (message.method === method) { clearTimeout(timer); listeners.delete(listener); done(message); }
  };
  listeners.add(listener);
});
const evaluate = async (expression) =>
  (await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true })).result.value;

await send("Page.enable");
await send("Runtime.enable");

async function go(url) {
  const loaded = waitFor("Page.loadEventFired");
  await send("Page.navigate", { url });
  await loaded;
}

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

if (process.env.SHOTS_SIGN_IN === "1" || process.env.SHOTS_SIGN_IN === "admin") {
  await go(`${base}/login`);
  const admin = process.env.SHOTS_SIGN_IN === "admin";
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
        body: JSON.stringify({ legalName: "UI Shots Shop LLC", storeName: "Dyqani Demo", taxNumber: "81" + Date.now().toString().slice(-7), businessAddress: "Rruga Demo 1, Prishtinë", contactEmail: window.__shots.email }) })).json();
      const approved = await fetch("/api/admin/sellers/" + application.id + "/approve", { method: "POST" });
      return [enabled.status, login.status, approved.status].join("/");
    })()`);
    console.log(`admin mfa/login/seller-approve: ${enrolled}`);
  }
}

for (const viewport of viewports) {
  await send("Emulation.setDeviceMetricsOverride", {
    width: viewport.width, height: viewport.height, deviceScaleFactor: viewport.scale, mobile: viewport.mobile,
  });
  await send("Emulation.setTouchEmulationEnabled", { enabled: viewport.mobile, maxTouchPoints: viewport.mobile ? 5 : 1 });
  for (const [name, path] of pages) {
    await go(`${base}${path}`);
    await sleep(2500);
    // Load lazy images by scrolling through the page, then return to the top.
    await evaluate(`(async () => {
      for (let y = 0; y < document.body.scrollHeight; y += 600) { window.scrollTo(0, y); await new Promise(r => setTimeout(r, 120)); }
      window.scrollTo(0, 0);
      await new Promise(r => setTimeout(r, 600));
    })()`);
    const { cssContentSize } = await send("Page.getLayoutMetrics");
    const height = Math.min(Math.ceil(cssContentSize.height), 6000);
    const shot = await send("Page.captureScreenshot", {
      format: "png",
      captureBeyondViewport: true,
      clip: { x: 0, y: 0, width: viewport.width, height, scale: 1 },
    });
    const file = join(outDir, `${name}-${viewport.name}.png`);
    writeFileSync(file, Buffer.from(shot.data, "base64"));
    console.log(`${file} (${viewport.width}x${height})`);
  }
}

socket.close();
chrome.kill();
await sleep(500);
try { rmSync(profile, { recursive: true, force: true }); } catch { /* Chrome may still hold files */ }
