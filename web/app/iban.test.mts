import assert from "node:assert/strict";
import test from "node:test";
import { isValidIban, maskIban, normalizeIban } from "./iban.ts";

test("valid IBANs pass", () => {
  for (const iban of ["XK051212012345678906", "AL47212110090000000235698741", "DE89370400440532013000", "MK07250120000058984", "CH9300762011623852957", "NO9386011117947", "BE68539007547034"]) {
    assert.equal(isValidIban(iban), true, iban);
  }
});

test("invalid IBANs fail", () => {
  for (const iban of ["", "XK051212012345678907", "XK05121201234567890", "ZZ391212012345678906", "XKAB1212012345678906", "XK05-1212-0123-4567-8906", "X"]) {
    assert.equal(isValidIban(iban), false, iban);
  }
});

test("accepts spaced lower-case input", () => {
  assert.equal(isValidIban(" xk05 1212 0123 4567 8906 "), true);
  assert.equal(normalizeIban(" xk05 1212 0123 4567 8906 "), "XK051212012345678906");
});

test("masks all but the country, check digits and last four", () => {
  assert.equal(maskIban("XK051212012345678906"), "XK05 •••• •••• •••• 8906");
  assert.equal(maskIban("NO9386011117947"), "NO93 •••• •••• 7947");
});

test("formatIban groups an IBAN in fours for reading aloud", async () => {
  const { formatIban } = await import("./iban.ts");
  assert.equal(formatIban("XK051212012345678906"), "XK05 1212 0123 4567 8906");
  assert.equal(formatIban("NO9386011117947"), "NO93 8601 1117 947");
});
