import assert from "node:assert/strict";
import test from "node:test";
import { isCrossSiteWrite } from "./cross-site.ts";

const url = "http://10.0.0.5:3000/api/cart";

function check(method: string, headers: Record<string, string>, publicUrl?: string, requestUrl = url) {
  return isCrossSiteWrite(method, new Headers(headers), requestUrl, publicUrl);
}

test("allows safe methods", () => {
  for (const method of ["GET", "HEAD", "OPTIONS"]) {
    assert.equal(check(method, { origin: "https://evil.example", "sec-fetch-site": "cross-site" }, "https://pantreg.com"), false);
  }
});

test("allows same-origin fetch metadata", () => {
  assert.equal(check("POST", { "sec-fetch-site": "same-origin" }), false);
  assert.equal(check("POST", { "sec-fetch-site": "none" }), false);
});

test("refuses cross-site fetch metadata", () => {
  assert.equal(check("POST", { "sec-fetch-site": "cross-site" }), true);
  assert.equal(check("DELETE", { "sec-fetch-site": "same-site" }), true);
});

test("allows the public origin behind a proxy", () => {
  assert.equal(check("POST", { origin: "https://pantreg.com" }, "https://pantreg.com"), false);
});

test("allows the forwarded host", () => {
  assert.equal(check("POST", { origin: "https://shop.test", "x-forwarded-host": "shop.test", "x-forwarded-proto": "https" }), false);
});

test("allows the request's own origin in development", () => {
  assert.equal(check("PUT", { origin: "http://localhost:3000" }, undefined, "http://localhost:3000/api/cart"), false);
});

test("refuses a foreign origin", () => {
  assert.equal(check("POST", { origin: "https://evil.example" }, "https://pantreg.com"), true);
  assert.equal(check("PATCH", { origin: "null" }, "https://pantreg.com"), true);
});

test("allows non-browser requests", () => {
  assert.equal(check("POST", {}), false);
});
