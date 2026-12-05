#!/usr/bin/env node
// Visual regression check: screenshots every storefront page on two builds,
// the frozen baseline and the candidate, at the same moment and against the
// same data, then compares them pixel by pixel. Run it through
// tests/visual-diff.ps1, which starts the baseline beside the live site.
// No npm packages: Chrome takes the screenshots and also compares them.
//
// usage: node scripts/visual-diff.mjs [out-dir]
// env:   VISUAL_BASELINE   baseline URL   (default http://127.0.0.1:3001)
//        VISUAL_CANDIDATE  candidate URL  (default http://127.0.0.1:3000)
//        VISUAL_SIGN_IN=1 (default) signs in a disposable customer so account
//          pages render; "admin" also covers /seller and /admin (about 30 s
//          longer, for a fresh TOTP code); "0" skips it.
//        VISUAL_TRACK_PATH=/orders/track?t=... adds a tracking-link page.
//        VISUAL_PAGES=name=/path,... replaces the page list.
//        VISUAL_TOLERANCE  per-channel difference ignored as noise (default 24)
//        VISUAL_MAX_CHANGED  percent of pixels allowed to differ (default 0:
//          the tolerance absorbs anti-aliasing, and identical builds match
//          exactly; a logo-only colour change is about 0.05%)
// Exits 1 when any page differs beyond VISUAL_MAX_CHANGED or changes size.
import { mkdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { launchChrome, sleep } from "./cdp.mjs";
import { cleanUp, signIn } from "./shots-auth.mjs";

const outDir = resolve(process.argv[2] ?? "visual-diff");
const baseline = (process.env.VISUAL_BASELINE ?? "http://127.0.0.1:3001").replace(/\/$/, "");
const candidate = (process.env.VISUAL_CANDIDATE ?? "http://127.0.0.1:3000").replace(/\/$/, "");
const signInMode = process.env.VISUAL_SIGN_IN ?? "1";
const tolerance = Number(process.env.VISUAL_TOLERANCE ?? 24);
const maxChanged = Number(process.env.VISUAL_MAX_CHANGED ?? 0);
const product = "/products/samsung-ue55u8092huxxh";

const pages = process.env.VISUAL_PAGES
  ? process.env.VISUAL_PAGES.split(",").map((entry) => entry.split("="))
  : [
    ["home", "/"],
    ["category", "/c/teknologji"],
    ["search", "/search?q=apple"],
    ["product", product],
    ["cart", "/cart"],
    ["checkout", "/checkout"],
    ["track", "/orders/track"],
    ...(process.env.VISUAL_TRACK_PATH ? [["track-link", process.env.VISUAL_TRACK_PATH]] : []),
    ["login", "/login"],
    ["merchants", "/merchants"],
    ["not-found", "/does-not-exist"],
    ...(signInMode !== "0" ? [["account", "/account"]] : []),
    ...(signInMode === "admin" ? [["seller", "/seller"], ["admin", "/admin"]] : []),
  ];
const viewports = [
  { name: "desktop", width: 1440, height: 900, mobile: false, scale: 1 },
  { name: "mobile", width: 390, height: 844, mobile: true, scale: 2 },
];

// Everything that moves or blinks is stopped, so only styling can differ.
// The browser's install prompt arrives at an arbitrary moment and would show
// the "Instalo aplikacionin" button on one build only: it is swallowed here.
const freeze = `(() => {
  window.addEventListener("beforeinstallprompt", (event) => { event.preventDefault(); event.stopImmediatePropagation(); }, true);
  const style = document.createElement("style");
  style.textContent = "*,*::before,*::after{animation:none!important;transition:none!important;caret-color:transparent!important;scroll-behavior:auto!important}";
  const add = () => document.head && !style.isConnected && document.head.append(style);
  add(); document.addEventListener("DOMContentLoaded", add);
})()`;

mkdirSync(outDir, { recursive: true });
const chrome = await launchChrome();
const { send, evaluate, go, close } = chrome;
await send("Page.addScriptToEvaluateOnNewDocument", { source: freeze });

// Session cookies ignore the port, so one sign-in covers both builds. The
// cart lives in each origin's localStorage: put the same product in both.
const signedIn = signInMode !== "0" ? await signIn({ evaluate, go }, candidate, signInMode) : {};
for (const origin of [baseline, candidate]) {
  await go(`${origin}${product}`);
  await sleep(1500);
  const added = await evaluate(`(() => {
    const button = [...document.querySelectorAll("main button")].find((b) => b.textContent.includes("Shto në shportë"));
    button?.click();
    return Boolean(button);
  })()`);
  if (!added) console.log(`warning: could not add the product to the cart on ${origin}`);
  await sleep(1200);
}

async function capture(url, viewport) {
  await go(url);
  // 3.5 s: older builds flash "Lidhja u rikthye." for 3 s after every load.
  await sleep(3500);
  await evaluate(`(async () => {
    await document.fonts.ready;
    for (let y = 0; y < document.body.scrollHeight; y += 600) { window.scrollTo(0, y); await new Promise(r => setTimeout(r, 100)); }
    window.scrollTo(0, 0);
    // Lazy images off to the side (a carousel's hidden slides) never load:
    // wait for the others, but never longer than 5 s.
    const pending = [...document.images].filter((img) => !img.complete).map((img) => new Promise((r) => { img.onload = img.onerror = r; }));
    await Promise.race([Promise.all(pending), new Promise((r) => setTimeout(r, 5000))]);
    document.activeElement?.blur?.();
    await new Promise(r => setTimeout(r, 400));
  })()`);
  const { cssContentSize } = await send("Page.getLayoutMetrics");
  const height = Math.min(Math.ceil(cssContentSize.height), 6000);
  const shot = await send("Page.captureScreenshot", {
    format: "png", captureBeyondViewport: true,
    clip: { x: 0, y: 0, width: viewport.width, height, scale: 1 },
  });
  return { data: shot.data, height };
}

// Compared inside Chrome: both PNGs onto canvases, then a pixel walk. The
// diff image is the baseline in grey with changed pixels in red.
const compare = (a, b) => evaluate(`(async () => {
  const load = (data) => new Promise((done, fail) => { const img = new Image(); img.onload = () => done(img); img.onerror = fail; img.src = "data:image/png;base64," + data; });
  const [one, two] = await Promise.all([load(${JSON.stringify(a)}), load(${JSON.stringify(b)})]);
  const width = Math.max(one.width, two.width), height = Math.max(one.height, two.height);
  const pixels = (img) => { const c = new OffscreenCanvas(width, height); const g = c.getContext("2d"); g.fillStyle = "#fff"; g.fillRect(0, 0, width, height); g.drawImage(img, 0, 0); return g.getImageData(0, 0, width, height).data; };
  const p = pixels(one), q = pixels(two);
  const out = new OffscreenCanvas(width, height); const g = out.getContext("2d"); const diff = g.createImageData(width, height);
  let changed = 0;
  for (let i = 0; i < p.length; i += 4) {
    const delta = Math.max(Math.abs(p[i] - q[i]), Math.abs(p[i + 1] - q[i + 1]), Math.abs(p[i + 2] - q[i + 2]));
    if (delta > ${tolerance}) { changed++; diff.data.set([230, 30, 30, 255], i); }
    else { const grey = 200 + (p[i] + p[i + 1] + p[i + 2]) / 3 * 55 / 255; diff.data.set([grey, grey, grey, 255], i); }
  }
  g.putImageData(diff, 0, 0);
  const blob = await out.convertToBlob({ type: "image/png" });
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let binary = ""; for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return { width, height, sizes: [one.width + "x" + one.height, two.width + "x" + two.height], changed, percent: changed / (width * height) * 100, diff: btoa(binary) };
})()`);

// A page that stalls (a promise in the page that never settles) fails on its
// own instead of hanging the whole run.
const withTimeout = (ms, work) => Promise.race([
  work(),
  new Promise((_, fail) => setTimeout(() => fail(new Error(`no result within ${ms / 1000} s`)), ms)),
]);

const rows = [];
// try/finally: a page that fails must not leave the signed-in test seller
// approved in the shop directory.
try {
  for (const viewport of viewports) {
    await send("Emulation.setDeviceMetricsOverride", {
      width: viewport.width, height: viewport.height, deviceScaleFactor: viewport.scale, mobile: viewport.mobile,
    });
    await send("Emulation.setTouchEmulationEnabled", { enabled: viewport.mobile, maxTouchPoints: viewport.mobile ? 5 : 1 });
    for (const [name, path] of pages) {
      const key = `${name}-${viewport.name}`;
      let before, after, result;
      try {
        [before, after, result] = await withTimeout(90_000, async () => {
          const one = await capture(`${baseline}${path}`, viewport);
          const two = await capture(`${candidate}${path}`, viewport);
          await go("about:blank");
          return [one, two, await compare(one.data, two.data)];
        });
      } catch (error) {
        rows.push({ key, path, pass: false, sameSize: false, sizes: ["?", "?"], changed: 0, percent: 0, error: error.message });
        console.log(`FAIL  ${key.padEnd(22)} ${error.message}`);
        await go("about:blank").catch(() => {});
        continue;
      }
      const sameSize = result.sizes[0] === result.sizes[1];
      const pass = sameSize && result.percent <= maxChanged;
      if (!pass || process.env.VISUAL_KEEP_ALL) {
        writeFileSync(join(outDir, `${key}-baseline.png`), Buffer.from(before.data, "base64"));
        writeFileSync(join(outDir, `${key}-candidate.png`), Buffer.from(after.data, "base64"));
        writeFileSync(join(outDir, `${key}-diff.png`), Buffer.from(result.diff, "base64"));
      }
      rows.push({ key, path, pass, sameSize, sizes: result.sizes, changed: result.changed, percent: result.percent });
      console.log(`${pass ? "same" : "DIFF"}  ${key.padEnd(22)} ${result.percent.toFixed(3).padStart(7)}% changed  ${sameSize ? result.sizes[0] : `size ${result.sizes.join(" -> ")}`}`);
    }
  }
} finally {
  await cleanUp({ evaluate, go }, candidate, signedIn).catch((error) => console.log(`seller cleanup failed: ${error.message}`));
  await close();
}

const failed = rows.filter((row) => !row.pass);
const report = [
  `# Visual diff`,
  ``,
  `Baseline ${baseline} vs candidate ${candidate}. A pixel counts as changed when a colour channel differs by more than ${tolerance}; a page passes at up to ${maxChanged}% changed pixels and the same size.`,
  ``,
  `| Page | Result | Changed | Size |`,
  `| --- | --- | ---: | --- |`,
  ...rows.map((row) => row.error ? `| ${row.key} (\`${row.path}\`) | **failed** | ${row.error} | |` : `| ${row.key} (\`${row.path}\`) | ${row.pass ? "same" : "**differs**"} | ${row.percent.toFixed(3)}% (${row.changed} px) | ${row.sameSize ? row.sizes[0] : row.sizes.join(" → ")} |`),
  ``,
  failed.length ? `${failed.length} of ${rows.length} differ: see <page>-diff.png (changed pixels in red) beside the two screenshots.` : `All ${rows.length} screenshots match.`,
].join("\n");
writeFileSync(join(outDir, "report.md"), report + "\n");
console.log(`\n${rows.length - failed.length} of ${rows.length} match; report: ${join(outDir, "report.md")}`);
process.exit(failed.length ? 1 : 0);
