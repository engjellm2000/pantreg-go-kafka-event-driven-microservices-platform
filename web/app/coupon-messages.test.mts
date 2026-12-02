import assert from "node:assert/strict";
import test from "node:test";
import { couponMessage } from "./coupon-messages.ts";

test("pricing coupon errors become Albanian", () => {
  assert.equal(couponMessage("you have already used this coupon"), "E ke përdorur tashmë këtë kupon.");
  assert.equal(couponMessage("sign in to use this coupon"), "Hyr në llogarinë tënde për ta përdorur këtë kupon.");
  assert.equal(couponMessage("coupon code was not found"), "Ky kod kuponi nuk ekziston.");
  assert.equal(couponMessage("coupon is no longer available; request a new quote"), "Kuponi nuk është më i disponueshëm. Hiqe dhe vazhdo pa të.");
});

test("the most specific reason wins", () => {
  assert.equal(couponMessage("coupon is not valid for this order: minimum order not reached"), "Kuponi kërkon një porosi më të madhe.");
  assert.equal(couponMessage("coupon is not valid for this order: currency differs"), "Kuponi nuk vlen për këtë monedhë.");
  assert.match(couponMessage("coupon is not valid for this order") ?? "", /ka skaduar/);
});

test("unknown coupon errors get a generic message; other errors are left alone", () => {
  assert.equal(couponMessage("coupon service exploded"), "Kuponi nuk mund të aplikohet tani.");
  assert.equal(couponMessage("quote is not active"), null);
  assert.equal(couponMessage(""), null);
  assert.equal(couponMessage(undefined), null);
});
