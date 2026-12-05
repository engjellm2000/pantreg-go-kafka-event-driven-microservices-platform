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
import { mkdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { launchChrome, sleep } from "./cdp.mjs";
import { cleanUp, signIn } from "./shots-auth.mjs";

const outDir = resolve(process.argv[2] ?? "screenshots");
const base = (process.argv[3] ?? "http://localhost:3000").replace(/\/$/, "");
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

mkdirSync(outDir, { recursive: true });
const { send, evaluate, go, close } = await launchChrome();

let signedIn = {};
if (process.env.SHOTS_SIGN_IN === "1" || process.env.SHOTS_SIGN_IN === "admin") {
  signedIn = await signIn({ evaluate, go }, base, process.env.SHOTS_SIGN_IN);
}

// try/finally: a page that fails must not leave the signed-in test seller
// approved in the shop directory.
try {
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
} finally {
  await cleanUp({ evaluate, go }, base, signedIn).catch((error) => console.log(`seller cleanup failed: ${error.message}`));
  await close();
}
