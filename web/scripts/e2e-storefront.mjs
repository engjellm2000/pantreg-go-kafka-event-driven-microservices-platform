#!/usr/bin/env node
// Browser end-to-end test of the storefront against a running stack.
//
// Desktop (1440px) and mobile (390px, touch) runs each:
//   home -> header search -> product -> add to cart -> cart -> COD checkout
//   -> confirmation -> guest order tracking (until the saga confirms it),
// plus mobile drawer and filter sheet, the legal and help pages (reached from
// the footer too) and the admin console's sign-in gate. Then, signed in: a guest taps ♡, signs
// in and returns to the product with it saved; the account wishlist adds it to
// the cart and removes it. Every visited page is checked for
// uncaught JS errors, horizontal overflow, html lang, a single h1, images
// without alt and buttons/links without an accessible name.
//
// usage: node scripts/e2e-storefront.mjs [base-url]     (default http://localhost:3000)
// Exits non-zero on the first failed step. Places real COD orders as guests,
// so run it only against a disposable local stack. The wishlist journey also
// creates a verified customer (needs IDENTITY_DEV_EXPOSE_TOKENS=true).
import { launchChrome, sleep } from "./cdp.mjs";
import { legalPages } from "../app/legal/legal-pages.ts";

const base = (process.argv[2] ?? "http://localhost:3000").replace(/\/$/, "");
const productId = process.env.E2E_PRODUCT ?? "samsung-ue55u8092huxxh";
const { send, evaluate, go, onEvent, close } = await launchChrome();

const pageErrors = [];
onEvent((message) => {
  if (message.method === "Runtime.exceptionThrown") {
    pageErrors.push(message.params.exceptionDetails.exception?.description ?? message.params.exceptionDetails.text);
  }
});

let failures = 0;
let passes = 0;
async function step(name, action) {
  const started = Date.now();
  try {
    await action();
    passes++;
    console.log(`  ok   ${name} (${Date.now() - started} ms)`);
  } catch (error) {
    failures++;
    console.log(`  FAIL ${name}: ${error instanceof Error ? error.message : error}`);
    throw error;
  }
}

const assert = (condition, message) => { if (!condition) throw new Error(message); };

/** Polls a page expression until it returns a truthy value. */
async function until(expression, label, timeout = 15_000) {
  const started = Date.now();
  const deadline = started + timeout;
  let value;
  while (Date.now() < deadline) {
    value = await evaluate(`(() => { const value = (${expression}); return value && typeof value === "object" ? true : value; })()`);
    if (value) {
      // E2E_VERBOSE=1 reports slow waits, to find what makes a step slow.
      if (process.env.E2E_VERBOSE && Date.now() - started > 2_000) console.log(`       waited ${Date.now() - started} ms for ${label}`);
      return value;
    }
    await sleep(250);
  }
  throw new Error(`timed out waiting for ${label}`);
}

/** Types into a field the way a user does, so React onChange fires. */
async function type(selector, text) {
  const found = await evaluate(`(() => { const el = document.querySelector(${JSON.stringify(selector)}); if (!el) return false; el.focus(); el.select?.(); return true; })()`);
  assert(found, `field ${selector} not found`);
  await send("Input.insertText", { text });
}

async function click(expression, label) {
  const clicked = await evaluate(`(() => { const el = ${expression}; if (!el) return false; el.scrollIntoView({ block: "center" }); el.click(); return true; })()`);
  assert(clicked, `${label} not found`);
}

const byText = (selector, text) =>
  `[...document.querySelectorAll(${JSON.stringify(selector)})].find((el) => el.textContent.includes(${JSON.stringify(text)}) && el.offsetParent !== null)`;

/** Structural accessibility and layout checks for the current page. */
async function checkPage(label) {
  const report = await evaluate(`(() => {
    const visible = (el) => el.offsetParent !== null || getComputedStyle(el).position === "fixed";
    const nameOf = (el) => (el.getAttribute("aria-label") || el.getAttribute("aria-labelledby") || el.textContent || el.getAttribute("title") || "").trim();
    return {
      lang: document.documentElement.lang,
      // Ignore Next's hidden streaming containers (div#S:n[hidden]): while a
      // streamed segment is being swapped in, its content briefly exists twice.
      h1: [...document.querySelectorAll("h1")].filter((h) => !h.closest("[hidden]")).length,
      h1Text: [...document.querySelectorAll("h1")].map((h) => {
        const path = []; let node = h.parentElement;
        while (node && path.length < 5) { path.push(node.tagName.toLowerCase() + (node.id ? "#" + node.id : "") + (node.hidden ? "[hidden]" : "")); node = node.parentElement; }
        return h.textContent.trim().slice(0, 30) + " @ " + path.join("<");
      }),
      overflow: document.documentElement.scrollWidth - window.innerWidth,
      imagesWithoutAlt: [...document.images].filter((img) => !img.hasAttribute("alt")).length,
      unnamedControls: [...document.querySelectorAll("button, a[href]")].filter((el) => visible(el) && !el.closest('[aria-hidden=true]') && !nameOf(el) && !el.querySelector("img[alt]:not([alt=''])")).map((el) => el.outerHTML.slice(0, 80)),
      // A live region is re-read whenever it changes: it must hold a short
      // message, never controls.
      liveRegionsWithControls: [...document.querySelectorAll('[role="status"], [role="alert"], [aria-live]:not([aria-live="off"])')]
        .filter((el) => el.querySelector("a[href], button, input, select, textarea"))
        .map((el) => el.outerHTML.slice(0, 80)),
      unlabelledFields: [...document.querySelectorAll("input:not([type=hidden]), select, textarea")]
        .filter((el) => visible(el) && !el.labels?.length && !el.getAttribute("aria-label") && !el.getAttribute("aria-labelledby"))
        .map((el) => el.outerHTML.slice(0, 80)),
      brokenDescriptions: [...document.querySelectorAll("[aria-describedby]")]
        .filter((el) => el.getAttribute("aria-describedby").split(/\\s+/).some((id) => !document.getElementById(id)))
        .map((el) => el.outerHTML.slice(0, 80)),
      headingSkips: (() => {
        const levels = [...document.querySelectorAll("h1, h2, h3, h4, h5, h6")]
          .filter((h) => !h.closest("[hidden]") && visible(h)).map((h) => [Number(h.tagName[1]), h.textContent.trim().slice(0, 30)]);
        return levels.filter(([level], i) => i > 0 && level > levels[i - 1][0] + 1).map(([level, text]) => "h" + level + " " + text);
      })(),
    };
  })()`);
  assert(report.lang === "sq", `${label}: html lang is "${report.lang}"`);
  assert(report.h1 === 1, `${label}: expected one h1, found ${report.h1}: ${report.h1Text.join(" | ")}`);
  assert(report.overflow <= 1, `${label}: page scrolls horizontally by ${report.overflow}px`);
  assert(report.imagesWithoutAlt === 0, `${label}: ${report.imagesWithoutAlt} images without alt`);
  assert(report.unnamedControls.length === 0, `${label}: controls without accessible name: ${report.unnamedControls.join(" | ")}`);
  assert(report.liveRegionsWithControls.length === 0, `${label}: live regions holding controls: ${report.liveRegionsWithControls.join(" | ")}`);
  assert(report.unlabelledFields.length === 0, `${label}: form fields without a label: ${report.unlabelledFields.join(" | ")}`);
  assert(report.brokenDescriptions.length === 0, `${label}: aria-describedby pointing nowhere: ${report.brokenDescriptions.join(" | ")}`);
  assert(report.headingSkips.length === 0, `${label}: heading levels skip: ${report.headingSkips.join(" | ")}`);
  assert(pageErrors.length === 0, `${label}: uncaught page errors: ${pageErrors.join(" | ")}`);
}

async function journey(viewport) {
  console.log(`\n${viewport.name} (${viewport.width}px)`);
  await send("Emulation.setDeviceMetricsOverride", {
    width: viewport.width, height: viewport.height, deviceScaleFactor: 1, mobile: viewport.mobile,
  });
  await send("Emulation.setTouchEmulationEnabled", { enabled: viewport.mobile, maxTouchPoints: viewport.mobile ? 5 : 1 });
  await send("Network.enable");
  await send("Network.clearBrowserCookies");
  await go(`${base}/`);
  await evaluate("localStorage.clear(), sessionStorage.clear(), true");

  await step("home renders shelves and categories", async () => {
    await go(`${base}/`);
    await until(`document.querySelectorAll("article").length >= 4`, "product cards");
    await until(`document.querySelector("#kategorite a[href^='/c/']")`, "category tiles");
    await checkPage("home");
  });

  if (viewport.mobile) {
    await step("mobile menu drawer opens with categories", async () => {
      await click(`document.querySelector('button[aria-label="Hap menynë"]')`, "menu button");
      await until(`document.querySelector('dialog[open]')?.textContent.includes("Kategoritë")`, "menu drawer");
      await send("Input.dispatchKeyEvent", { type: "keyDown", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 });
      await until(`!document.querySelector('dialog[open]')`, "drawer closed by Escape");
    });
  }

  await step("progress bar shows during navigation and then hides", async () => {
    await until(`document.querySelector("[data-navigation-progress]")`, "progress bar element");
    // Wait for hydration: the click listener is attached in an effect.
    await sleep(1500);
    await evaluate(`(() => {
      window.__progressSeen = false;
      const bar = document.querySelector("[data-navigation-progress]");
      new MutationObserver(() => { if (bar.dataset.navigationProgress === "active") window.__progressSeen = true; })
        .observe(bar, { attributes: true });
      // A real next/link (footer "Të gjitha produktet") to the uncached search page.
      document.querySelector('footer a[href="/search"]').click();
      return true;
    })()`);
    await until(`location.pathname === "/search"`, "search page after link click");
    assert(await evaluate("window.__progressSeen === true"), "progress bar never became active");
    await until(`document.querySelector("[data-navigation-progress]")?.dataset.navigationProgress === "idle"`, "progress bar hidden after navigation", 5_000);
    await go(`${base}/`);
  });

  await step("header search shows suggestions and results", async () => {
    const input = viewport.mobile ? "#site-search-inputmobile" : "#site-search-input";
    await type(input, "samsung");
    await until(`document.querySelector('[role="listbox"] [role="option"]')`, "search suggestions");
    await evaluate(`document.querySelector(${JSON.stringify(input)}).form.requestSubmit(), true`);
    await until(`location.pathname === "/search" && document.querySelectorAll("article").length > 0`, "search results");
    await until(`document.querySelector("article img")`, "result images");
    await checkPage("search");
  });

  if (viewport.mobile) {
    await step("mobile filter sheet opens and closes", async () => {
      await click(byText("button", "Filtrat"), "filters button");
      await until(`document.querySelector('dialog[open]')?.textContent.includes("Kategoria")`, "filter sheet");
      await click(byText('dialog[open] button', "Shfaq"), "show results button");
      await until(`!document.querySelector('dialog[open]')`, "filter sheet closed");
    });
  } else {
    await step("category facet narrows results", async () => {
      // Old filter links redirect to the cacheable category path.
      await go(`${base}/search?category=Teknologji`);
      assert(await evaluate("location.pathname") === "/c/teknologji", `expected /c/teknologji, got ${await evaluate("location.pathname")}`);
      const before = await until(`document.querySelectorAll("main article").length`, "category results");
      await click(`[...document.querySelectorAll("aside button[aria-pressed]")].find((b) => b.textContent.startsWith("Telefona"))`, "Telefona facet");
      await until(`location.pathname === "/c/teknologji/telefona" && document.querySelectorAll("main article").length > 0 && document.querySelectorAll("main article").length <= ${before}`, "narrowed results on the subcategory URL");
      await until(`[...document.querySelectorAll('[aria-label="Filtrat aktivë"] button')].some((b) => b.textContent.includes("Telefona"))`, "active filter chip");
      await checkPage("category");
      // A refinement leaves the cached path for /search; a direct load of the
      // subcategory path renders it on its own.
      await click(`[...document.querySelectorAll("aside button[aria-pressed]")].find((b) => b.textContent.trim() === "Pantreg")`, "Pantreg seller filter");
      await until(`location.pathname === "/search" && location.search.includes("merchantType=OWN")`, "refined /search URL");

      // Brand facet: scoped to the category, and filtering returns only that brand.
      await go(`${base}/c/teknologji`);
      const brands = await until(`(() => {
        const set = [...document.querySelectorAll("aside fieldset")].find((f) => f.querySelector("legend")?.textContent.includes("Marka"));
        return set && [...set.querySelectorAll("button[aria-pressed]")].map((b) => b.firstElementChild?.lastElementChild?.textContent.trim()).join(",");
      })()`, "brand facet");
      assert(brands.split(",").includes("Apple") && !brands.includes("Lattafa"), `brand facet not scoped to Teknologji: ${brands}`);
      // The cached page's HTML arrives before React hydrates it; retry the
      // click until the filter takes effect.
      for (let attempt = 0; attempt < 20 && !(await evaluate(`location.search.includes("brand=Apple")`)); attempt++) {
        await click(`[...document.querySelectorAll("aside fieldset button[aria-pressed]")].find((b) => b.firstElementChild?.lastElementChild?.textContent.trim() === "Apple")`, "Apple brand");
        await sleep(400);
      }
      await until(`location.search.includes("brand=Apple") && document.querySelectorAll("main article").length > 0`, "brand-filtered results");
      const otherBrands = await until(`(() => { const cards = [...document.querySelectorAll("main article")]; return cards.length && !document.querySelector("main[aria-busy='true'] , section[aria-busy='true']") ? String(cards.filter((card) => card.querySelector("p")?.textContent.trim() !== "Apple").length) : ""; })()`, "settled brand results");
      assert(otherBrands === "0", `${otherBrands} non-Apple products after filtering by Apple`);
      await go(`${base}/c/teknologji/telefona`);
      // React may hold a streamed segment hidden until its images load; wait
      // for the visible heading, not the copy in the hidden container.
      await until(`[...document.querySelectorAll("h1")].some((h) => !h.closest("[hidden]") && h.textContent.includes("Telefona")) && document.querySelectorAll("main article").length > 0`, "direct subcategory page");
      await checkPage("subcategory");
    });
  }

  if (!viewport.mobile) {
    await step("price sort works without choosing a currency first", async () => {
      await go(`${base}/search?q=samsung`);
      await sleep(1500);
      const sortable = await evaluate(`!document.querySelector('#search-sort option[value="price-asc"]').disabled`);
      assert(sortable, "price sort is disabled although all results share one currency");
      await evaluate(`(() => { const select = document.querySelector("#search-sort");
        Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(select, "price-asc");
        select.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`);
      await until(`location.search.includes("sort=price-asc") && location.search.includes("currency=EUR") && !document.querySelector("section[aria-busy='true']")`, "price-sorted results");
      await sleep(800);
      const prices = await evaluate(`[...document.querySelectorAll("main article")].map((a) => Number(a.querySelector(".tabular")?.textContent.replace(/[^0-9,]/g, "").replace(",", ".")))`);
      assert(prices.length > 1 && prices.every((price, i) => i === 0 || prices[i - 1] <= price), `prices not ascending: ${prices.join(", ")}`);
    });
  }

  await step("product page shows VAT price, stock and adds to cart", async () => {
    await go(`${base}/products/${productId}`);
    await until(`document.body.innerText.includes("TVSH")`, "VAT note");
    await until(`[...document.querySelectorAll("button")].some((b) => (b.getAttribute("aria-label") || "").startsWith("Shto ") && !b.disabled)`, "enabled add-to-cart");
    await checkPage("product");
    await click(`[...document.querySelectorAll("button")].find((b) => (b.getAttribute("aria-label") || "").startsWith("Shto ") && b.offsetParent !== null)`, "add to cart");
    await until(`document.body.innerText.includes("U shtua në shportë")`, "added toast");
    await until(`document.querySelector('a[href="/cart"]')?.getAttribute("aria-label")?.includes("1 artikull")`, "cart count 1");
  });

  await step("cart groups by seller and shows totals", async () => {
    await go(`${base}/cart`);
    await until(`document.body.innerText.includes("Dërgesa nga")`, "seller group");
    await until(`document.body.innerText.includes("Totali i vlerësuar")`, "summary");
    await checkPage("cart");
    await click(`document.querySelector('a[href="/checkout"]')`, "checkout button");
    await until(`location.pathname === "/checkout"`, "checkout page");
  });

  let reference = "";
  await step("COD checkout places the order", async () => {
    await until(`document.querySelector("#checkout-name")`, "checkout form");
    await type("#checkout-name", "E2E Blerës");
    await type("#checkout-email", `e2e-${Date.now()}@example.test`);
    await type("#checkout-phone", "+383 44 555 111");
    await type("#checkout-address", "Rruga E2E 1");
    await type("#checkout-city", "Prishtinë");
    await until(`document.body.innerText.includes("Përfshirë TVSH")`, "server quote with VAT");
    assert(await evaluate(`document.querySelector('input[name="payment"][value="cod"]').checked`), "COD is not the default");
    await checkPage("checkout");
    await click(`document.querySelector('form[aria-labelledby="checkout-title"] button[type="submit"]')`, "place order");
    reference = await until(`document.body.innerText.includes("Faleminderit") && [...document.querySelectorAll("p")].find((p) => p.textContent.trim() === "Referenca e porosisë")?.nextElementSibling?.textContent.trim()`, "confirmation", 30_000);
    assert(/^[0-9a-f]{32}$/.test(reference), `unexpected reference "${reference}"`);
    await until(`!document.querySelector('a[href="/cart"]')?.getAttribute("aria-label")?.includes("1 artikull")`, "cart emptied");
  });

  await step("guest tracking shows the confirmed order", async () => {
    await click(`document.querySelector('a[href^="/orders/track?reference="]')`, "track link");
    await until(`location.pathname === "/orders/track"`, "tracking page");
    const deadline = Date.now() + 60_000;
    let status = "";
    while (Date.now() < deadline) {
      // Each lookup clears the previous result, so read only once it settles.
      await until(`!document.body.innerText.includes("Po kontrollojmë")`, "lookup finished");
      status = await evaluate(`document.querySelector("#tracked-order-title")?.parentElement?.innerText ?? ""`);
      if (status.includes("E konfirmuar")) break;
      await sleep(2000);
      await click(byText("button", "Rifresko statusin") + " ?? " + byText("button", "Shfaq statusin"), "refresh status");
      await sleep(300);
    }
    if (!status.includes("E konfirmuar")) {
      const page = await evaluate(`[document.querySelector("#track-reference")?.value?.length, document.querySelector("#track-key")?.value?.length, document.querySelector('[role="alert"]')?.innerText, localStorage.getItem("shopclass-guest-order-tracking")?.length, document.querySelector("main")?.innerText.replace(/\s+/g, " ").slice(0, 400)]`);
      throw new Error(`order not confirmed within 60 s: "${status.replace(/\s+/g, " ")}" page=${JSON.stringify(page)}`);
    }
    // The order is a titled section; a short status line announces it, and
    // the key's hint is read with the key.
    const tracked = await evaluate(`({
      heading: document.querySelector("#tracked-order-title")?.tagName,
      announced: document.querySelector("p.sr-only[role=status]")?.textContent ?? "",
      keyHint: document.getElementById(document.querySelector("#track-key")?.getAttribute("aria-describedby") ?? "")?.textContent ?? "",
    })`);
    assert(tracked.heading === "H2", `order title is ${tracked.heading}, want H2`);
    assert(tracked.announced.includes("E konfirmuar"), `status line says "${tracked.announced}"`);
    assert(tracked.keyHint.includes("ID privat"), `key hint not linked: "${tracked.keyHint}"`);
    await checkPage("tracking");
  });

  await step("an invalid tracking link is explained and announced", async () => {
    await go(`${base}/orders/track?t=AAAA.BBBB`);
    const alert = await until(`document.querySelector('main [role="alert"]')?.textContent`, "invalid link alert");
    assert(alert.includes("nuk është e vlefshme"), `alert says "${alert}"`);
    await checkPage("invalid tracking link");
  });

  for (const [label, path] of [["login", "/login"], ["merchants", "/merchants"], ["404", "/does-not-exist"]]) {
    await step(`${label} page passes structural checks`, async () => {
      await go(`${base}${path}`);
      await sleep(800);
      await checkPage(label);
    });
  }

  await step("the footer links every legal page and opens the terms", async () => {
    await go(`${base}/`);
    await until(`document.querySelector('footer a[href="/kushtet"]')`, "footer terms link");
    const hrefs = await evaluate(`[...document.querySelectorAll("footer a")].map((a) => a.getAttribute("href"))`);
    const missing = legalPages.filter((page) => !hrefs.includes(page.href)).map((page) => page.href);
    assert(missing.length === 0, `footer has no link to ${missing.join(", ")}`);
    await click(`document.querySelector('footer a[href="/kushtet"]')`, "footer terms link");
    await until(`location.pathname === "/kushtet" && document.querySelector("h1")?.textContent.trim() === "Kushtet e përdorimit"`, "terms page opened from the footer");
  });

  for (const page of legalPages) {
    await step(`${page.href} loads with its title and passes structural checks`, async () => {
      await go(`${base}${page.href}`);
      await until(`document.querySelector("h1")?.textContent.trim() === ${JSON.stringify(page.title)}`, `${page.href} heading`);
      const title = await evaluate("document.title");
      assert(title.startsWith(page.title), `${page.href}: tab title is "${title}"`);
      await checkPage(page.href);
    });
  }

  await step("the admin console sends anonymous visitors to sign in", async () => {
    await go(`${base}/admin`);
    await until(`location.pathname === "/login"`, "redirect to sign-in");
    const next = await evaluate(`new URLSearchParams(location.search).get("next")`);
    assert(next === "/admin", `login next is ${next}, want /admin`);
  });
}

/**
 * Creates a verified customer through the gateway. Needs a dev stack with
 * IDENTITY_DEV_EXPOSE_TOKENS=true, which returns the email verification token.
 * The password is random and never printed.
 */
async function createCustomer() {
  const gateway = (process.env.E2E_GATEWAY ?? "http://localhost:8080").replace(/\/$/, "");
  const suffix = crypto.randomUUID().slice(0, 8);
  const email = `e2e-wishlist-${suffix}@e2e.test`;
  const password = `E2e!${crypto.randomUUID()}`;
  const post = async (path, body) => {
    const response = await fetch(`${gateway}${path}`, {
      method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body),
    });
    const text = await response.text();
    assert(response.ok, `${path}: ${response.status} ${text.slice(0, 160)}`);
    return text ? JSON.parse(text) : {};
  };
  const registered = await post("/v1/auth/register", { email, password, firstName: "E2E", lastName: "Wishlist" });
  assert(registered.verificationToken, "verification token not exposed; set IDENTITY_DEV_EXPOSE_TOKENS=true");
  await post("/v1/auth/verify-email", { token: registered.verificationToken });
  return { email, password };
}

/**
 * Wishlist: a guest taps ♡, signs in, comes back to the product with it
 * saved, then uses the list (add to cart, remove) and the removal persists.
 */
async function wishlistJourney() {
  console.log("\nwishlist (desktop, signed in)");
  await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  await send("Emulation.setTouchEmulationEnabled", { enabled: false, maxTouchPoints: 1 });
  await send("Network.clearBrowserCookies");
  await go(`${base}/`);
  await evaluate("localStorage.clear(), sessionStorage.clear(), true");
  const productPath = `/products/${encodeURIComponent(productId)}`;

  await step("guest ♡ leads to sign-in and remembers the product", async () => {
    await go(`${base}${productPath}`);
    await until(`document.querySelector('main [aria-label^="Hyr për të ruajtur"]')`, "guest heart");
    await click(`document.querySelector('main [aria-label^="Hyr për të ruajtur"]')`, "guest heart");
    await until(`location.pathname === "/login"`, "login page");
    const next = await evaluate(`new URLSearchParams(location.search).get("next")`);
    assert(next === productPath, `login next is ${next}, want ${productPath}`);
    const pending = await evaluate(`JSON.parse(localStorage.getItem("shopclass-pending-favorite") ?? "null")?.productId`);
    assert(pending === productId, `pending favorite is ${pending}`);
  });

  await step("after sign-in the product is saved and the shopper is back on it", async () => {
    const { email, password } = await createCustomer();
    await until(`document.querySelector('input[name="email"]')`, "login form");
    await type('input[name="email"]', email);
    await click(`document.querySelector("button.auth-submit")`, "continue with email");
    await until(`document.querySelector('input[name="password"]')`, "password step");
    await type('input[name="password"]', password);
    await click(`document.querySelector("button.auth-submit")`, "sign-in button");
    await until(`location.pathname === ${JSON.stringify(productPath)}`, "return to the product", 20_000);
    await until(`document.body.innerText.includes("u ruajt te lista e dëshirave")`, "saved toast", 20_000);
    await until(`document.querySelector('main [aria-pressed="true"][aria-label^="Hiq "]')`, "heart shown as saved");
    const pending = await evaluate(`localStorage.getItem("shopclass-pending-favorite")`);
    assert(pending === null, "pending favorite was not cleared");
    await checkPage("product (signed in)");
  });

  await step("the account list shows it and adds it to the cart", async () => {
    await go(`${base}/account#te-ruajtura`);
    await until(`document.querySelector(".saved-product-card")`, "saved product card", 20_000);
    const cards = await evaluate(`document.querySelectorAll(".saved-product-card").length`);
    assert(cards === 1, `expected 1 saved product, found ${cards}`);
    await checkPage("account wishlist");
    await click(`document.querySelector('.saved-product-card [aria-label^="Shto "][aria-label$=" në shportë"]')`, "add to cart from wishlist");
    await until(`document.body.innerText.includes("U shtua në shportë")`, "added-to-cart toast");
  });

  await step("removing it empties the list, and stays removed after reload", async () => {
    await click(byText(".saved-product-card button", "Hiq"), "remove from wishlist");
    await until(`document.body.innerText.includes("Nuk ke produkte të ruajtura")`, "empty wishlist");
    // A real reload: navigating to the same URL only changes the hash (no
    // load event), and the empty state is already on screen. The marker
    // proves the page was replaced before the list is checked again.
    await evaluate("window.__beforeReload = true");
    await send("Page.reload", { ignoreCache: true });
    await until(`!window.__beforeReload && document.readyState === "complete"`, "page reloaded");
    await until(`document.body.innerText.includes("Nuk ke produkte të ruajtura")`, "still empty after reload", 20_000);
    await go(`${base}${productPath}`);
    await until(`document.querySelector('main [aria-pressed="false"][aria-label^="Ruaj "]')`, "heart shown as not saved");
  });
}

try {
  await journey({ name: "desktop", width: 1440, height: 900, mobile: false });
  await journey({ name: "mobile", width: 390, height: 844, mobile: true });
  await wishlistJourney();
} catch {
  // step() already printed the failure.
} finally {
  await close();
}
console.log(`\n${passes} passed, ${failures} failed`);
process.exit(failures ? 1 : 0);
