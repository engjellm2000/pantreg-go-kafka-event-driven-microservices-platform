import assert from "node:assert/strict";
import test from "node:test";
import { formatPrice } from "./format-price.ts";

test("formats euro prices consistently for server and browser rendering", () => {
  assert.equal(formatPrice(349900, "EUR"), "3.499,00€");
  assert.equal(formatPrice(1900, "EUR"), "19,00€");
  assert.equal(formatPrice(999, "EUR"), "9,99€");
});

test("formats unsupported and invalid prices safely", () => {
  assert.equal(formatPrice(3490, "ALL"), "34,90 L");
  assert.equal(formatPrice(-1, "EUR"), "Çmim i padisponueshëm");
  assert.equal(formatPrice(Number.NaN, "EUR"), "Çmim i padisponueshëm");
});
