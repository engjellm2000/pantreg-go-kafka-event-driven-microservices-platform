import assert from "node:assert/strict";
import test from "node:test";
import { applyCorrelationHeaders, clientAddress } from "./correlation.ts";

test("uses the address recorded by the trusted proxy, not client-supplied entries", () => {
  assert.equal(clientAddress("6.6.6.6, 203.0.113.7", 1), "203.0.113.7");
  assert.equal(clientAddress("6.6.6.6, 203.0.113.7, 10.0.0.2", 2), "203.0.113.7");
  assert.equal(clientAddress("203.0.113.7", 3), "203.0.113.7");
});

test("rejects missing or non-IP forwarded values", () => {
  assert.equal(clientAddress(null, 1), null);
  assert.equal(clientAddress("", 1), null);
  assert.equal(clientAddress("not-an-ip", 1), null);
  assert.equal(clientAddress("::ffff:198.51.100.4", 1), "198.51.100.4");
});

test("forwards a single client address to the gateway", () => {
  const request = new Request("http://localhost/api/search", {
    headers: { "x-forwarded-for": "6.6.6.6, 198.51.100.9", "x-correlation-id": "abc" },
  });
  const headers = new Headers();
  applyCorrelationHeaders(request, headers);
  assert.equal(headers.get("x-forwarded-for"), "198.51.100.9");
  assert.equal(headers.get("x-correlation-id"), "abc");
});
