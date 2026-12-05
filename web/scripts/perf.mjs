#!/usr/bin/env node
// Page speed on a mid-range phone, the way Lighthouse's mobile run does it:
// 390px screen, slow 4G (150 ms RTT, 1.6 Mbps down, 750 Kbps up), CPU 4x
// slower, empty cache. Prints TTFB, FCP, LCP, CLS, total blocking time and
// the bytes each page downloads by type. No npm packages.
//
// usage: node scripts/perf.mjs [base-url]      (default http://localhost:3000)
// env:   PERF_PAGES=name=/path,...   PERF_RUNS=2 (median of runs)
import { launchChrome, sleep } from "./cdp.mjs";

const base = (process.argv[2] ?? "http://localhost:3000").replace(/\/$/, "");
const runs = Number(process.env.PERF_RUNS ?? 2);
const pages = process.env.PERF_PAGES
  ? process.env.PERF_PAGES.split(",").map((entry) => entry.split("="))
  : [["home", "/"], ["category", "/c/teknologji"], ["search", "/search?q=apple"],
    ["product", "/products/samsung-ue55u8092huxxh"], ["cart", "/cart"], ["checkout", "/checkout"]];

// Collected in the page from the first byte: paint, LCP, layout shifts, long tasks.
const observe = `(() => {
  const m = window.__perf = { lcp: 0, lcpElement: "", cls: 0, tbt: 0, longTasks: 0 };
  new PerformanceObserver((list) => { for (const e of list.getEntries()) { m.lcp = e.startTime; m.lcpElement = (e.element?.tagName ?? "") + (e.url ? " " + e.url.slice(-60) : ""); } }).observe({ type: "largest-contentful-paint", buffered: true });
  new PerformanceObserver((list) => { for (const e of list.getEntries()) if (!e.hadRecentInput) m.cls += e.value; }).observe({ type: "layout-shift", buffered: true });
  new PerformanceObserver((list) => { for (const e of list.getEntries()) { m.longTasks++; m.tbt += Math.max(0, e.duration - 50); } }).observe({ type: "longtask", buffered: true });
})()`;

const { send, evaluate, go, close, onEvent } = await launchChrome();
await send("Network.enable");
await send("Network.setCacheDisabled", { cacheDisabled: true });
// The site's service worker caches scripts; every run must be a first visit.
await send("Network.setBypassServiceWorker", { bypass: true });
await send("Network.emulateNetworkConditions", { offline: false, latency: 150, downloadThroughput: 1_638_400 / 8, uploadThroughput: 750_000 / 8 });
await send("Emulation.setCPUThrottlingRate", { rate: 4 });
await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
await send("Page.addScriptToEvaluateOnNewDocument", { source: observe });

let types = new Map(), bytes = {}, inFlight = new Set(), lastActivity = 0;
onEvent((message) => {
  if (message.method === "Network.requestWillBeSent") { inFlight.add(message.params.requestId); lastActivity = Date.now(); }
  // A request counts as done once its response arrives (Chrome sometimes never
  // reports bodiless 401s as finished).
  if (message.method === "Network.loadingFinished" || message.method === "Network.loadingFailed" ||
      (message.method === "Network.responseReceived" && message.params.response.status >= 300)) { inFlight.delete(message.params.requestId); lastActivity = Date.now(); }
  if (message.method === "Network.responseReceived" && message.params.type) types.set(message.params.requestId, message.params.type);
  if (message.method === "Network.requestWillBeSent" && message.params.type) types.set(message.params.requestId, message.params.type);
  if (message.method === "Network.loadingFinished") {
    const type = types.get(message.params.requestId) ?? "Other";
    bytes[type] = (bytes[type] ?? 0) + message.params.encodedDataLength;
  }
});

const median = (values) => [...values].sort((a, b) => a - b)[Math.floor(values.length / 2)];
const rows = [];
for (const [name, path] of pages) {
  const samples = [];
  for (let run = 0; run < runs; run++) {
    await go("about:blank");
    types = new Map(); bytes = {}; inFlight = new Set();
    const started = Date.now();
    await go(base + path);
    // Wait for the network to go quiet (1 s without requests), up to 45 s: the
    // time everything the page asks for takes, images included.
    while (Date.now() - started < 45_000 && (inFlight.size > 0 || Date.now() - lastActivity < 1000)) await sleep(200);
    const idle = Date.now() - started;
    const metrics = await evaluate(`(() => {
      const nav = performance.getEntriesByType("navigation")[0];
      const fcp = performance.getEntriesByName("first-contentful-paint")[0]?.startTime ?? 0;
      return { ttfb: nav.responseStart, fcp, ...window.__perf, requests: performance.getEntriesByType("resource").length + 1 };
    })()`);
    samples.push({ ...metrics, idle, bytes: { ...bytes } });
  }
  const pick = (key) => median(samples.map((s) => s[key]));
  const last = samples.at(-1);
  const kb = (type) => ((last.bytes[type] ?? 0) / 1024).toFixed(0);
  const totalKb = (Object.values(last.bytes).reduce((a, b) => a + b, 0) / 1024).toFixed(0);
  rows.push({ name, idle: pick("idle"), ttfb: pick("ttfb"), fcp: pick("fcp"), lcp: pick("lcp"), cls: pick("cls"), tbt: pick("tbt"), lcpElement: last.lcpElement, totalKb, js: kb("Script"), css: kb("Stylesheet"), img: kb("Image"), font: kb("Font"), doc: kb("Document"), data: kb("Fetch"), requests: last.requests });
}
await close();

const ms = (v) => `${(v / 1000).toFixed(2)}s`;
console.log("page        TTFB    FCP     LCP     CLS    TBT    idle    total  JS   CSS  img  font doc  fetch req  LCP element");
for (const r of rows) {
  console.log(`${r.name.padEnd(10)} ${ms(r.ttfb).padStart(6)} ${ms(r.fcp).padStart(6)} ${ms(r.lcp).padStart(6)} ${r.cls.toFixed(3).padStart(6)} ${String(Math.round(r.tbt)).padStart(5)}ms ${ms(r.idle).padStart(6)} ${(r.totalKb + "KB").padStart(6)} ${r.js.padStart(4)} ${r.css.padStart(4)} ${r.img.padStart(4)} ${r.font.padStart(4)} ${r.doc.padStart(4)} ${r.data.padStart(4)} ${String(r.requests).padStart(4)}  ${r.lcpElement}`);
}
