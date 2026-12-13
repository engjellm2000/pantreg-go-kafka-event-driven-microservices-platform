import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { business, isPlaceholder, sellerTerms } from "./business.ts";

test("business details carry every field the legal pages print", () => {
  for (const key of ["legalName", "businessNumber", "address", "supportEmail", "supportPhone", "supportHours"] as const) {
    assert.equal(typeof business[key], "string", key);
    assert.ok(business[key].trim().length > 0, key);
  }
  assert.match(business.supportEmail, /^[^@\s]+@[^@\s]+\.[^@\s]+$/);
});

test("placeholder is a boolean the release gate can read", () => {
  assert.equal(typeof isPlaceholder, "boolean");
});

test("seller terms carry a version and positive numbers", () => {
  assert.ok(sellerTerms.version.length > 0 && sellerTerms.version.length <= 32);
  assert.ok(sellerTerms.commissionPercent > 0 && sellerTerms.commissionPercent < 100);
  assert.ok(Number.isInteger(sellerTerms.payoutHoldDays) && sellerTerms.payoutHoldDays > 0);
});

// The seller terms page prints these figures; the services apply them.
test("seller terms match the commission and payout hold the services apply", async () => {
  const repo = (path: string) => readFile(new URL(`../../${path}`, import.meta.url), "utf8");
  const commission = (await repo("services/commissions/cmd/commissions/main.go")).match(/const commissionPercent = (\d+)/);
  const hold = (await repo("services/settlements/cmd/settlements/main.go")).match(/const defaultHoldDays = (\d+)/);
  assert.ok(commission && hold, "commissionPercent or defaultHoldDays not found in the Go sources");
  assert.equal(sellerTerms.commissionPercent, Number(commission[1]), "commission");
  assert.equal(sellerTerms.payoutHoldDays, Number(hold[1]), "hold days");
  // Compose and the manifests set SETTLEMENT_HOLD_DAYS explicitly; they must agree too.
  assert.match(await repo("docker-compose.yml"), new RegExp(`SETTLEMENT_HOLD_DAYS: \\$\\{SETTLEMENT_HOLD_DAYS:-${sellerTerms.payoutHoldDays}\\}`));
  assert.match(await repo("infrastructure/kubernetes/generate.py"), new RegExp(`SETTLEMENT_HOLD_DAYS: "${sellerTerms.payoutHoldDays}"`));
});
