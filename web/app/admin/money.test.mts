import assert from "node:assert/strict";
import test from "node:test";
import { amountInput, byAmountOwed, parseAmountMinor } from "./money.ts";

test("parseAmountMinor reads euros typed with a comma or a dot", () => {
  assert.equal(parseAmountMinor("15"), 1500);
  assert.equal(parseAmountMinor("15,5"), 1550);
  assert.equal(parseAmountMinor("15.50"), 1550);
  assert.equal(parseAmountMinor(" 0,99 "), 99);
});

test("parseAmountMinor refuses what is not a positive amount in cents", () => {
  for (const input of ["", "0", "0,00", "abc", "-5", "1,234", "1.234,56", "15,", "9999999999"]) {
    assert.equal(parseAmountMinor(input), null, input);
  }
});

test("amountInput shows minor units the way staff type them", () => {
  assert.equal(amountInput(123456), "1234,56");
  assert.equal(amountInput(5), "0,05");
  assert.equal(amountInput(1500), "15,00");
});

test("byAmountOwed puts shops that can be paid now first, then those with the most pending", () => {
  const balances = [
    { sellerId: "a", availableMinor: 0, pendingMinor: 3570 },
    { sellerId: "b", availableMinor: 2460, pendingMinor: 0 },
    { sellerId: "c", availableMinor: 0, pendingMinor: 9000 },
    { sellerId: "d", availableMinor: 5000, pendingMinor: 100 },
  ];
  assert.deepEqual([...balances].sort(byAmountOwed).map((balance) => balance.sellerId), ["d", "b", "c", "a"]);
});
