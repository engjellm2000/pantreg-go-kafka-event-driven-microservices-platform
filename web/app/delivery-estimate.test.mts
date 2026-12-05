import assert from "node:assert/strict";
import test from "node:test";
import { addBusinessDays, arrivalWindow, deliveryDays, slowestDeliveryDays } from "./delivery-estimate.ts";

test("deliveryDays uses the seller's estimate, else the 2–4 day default", () => {
  assert.deepEqual(deliveryDays({ estimatedDeliveryMinBusinessDays: 1, estimatedDeliveryMaxBusinessDays: 3 }), { min: 1, max: 3 });
  assert.deepEqual(deliveryDays({}), { min: 2, max: 4 });
  assert.deepEqual(deliveryDays({ estimatedDeliveryMinBusinessDays: 5, estimatedDeliveryMaxBusinessDays: 2 }), { min: 2, max: 4 });
  assert.deepEqual(slowestDeliveryDays([{}, { estimatedDeliveryMinBusinessDays: 3, estimatedDeliveryMaxBusinessDays: 7 }]), { min: 3, max: 7 });
});

test("business days skip weekends and fixed holidays", () => {
  // Friday 4 December 2026 + 1 business day = Monday 7 December.
  assert.equal(addBusinessDays(new Date("2026-12-04T00:00:00Z"), 1).toISOString().slice(0, 10), "2026-12-07");
  // Thursday 24 December + 1 = Monday 28 December (25 December is a holiday).
  assert.equal(addBusinessDays(new Date("2026-12-24T00:00:00Z"), 1).toISOString().slice(0, 10), "2026-12-28");
});

test("arrivalWindow names the days in Albanian, in Kosovo's time zone", () => {
  // Thursday 3 December, 14:00 in Prishtina.
  assert.equal(arrivalWindow({ min: 2, max: 4 }, new Date("2026-12-03T13:00:00Z")), "e hënë 7 – e mërkurë 9 dhjetor");
  // 23:30 UTC on 3 December is already Friday 4 December in Prishtina.
  assert.equal(arrivalWindow({ min: 1, max: 1 }, new Date("2026-12-03T23:30:00Z")), "e hënë 7 dhjetor");
  // Across a month end, skipping 1–2 January (holidays) and the weekend.
  assert.equal(arrivalWindow({ min: 2, max: 4 }, new Date("2026-12-28T10:00:00Z")), "e mërkurë 30 dhjetor – e hënë 4 janar");
});
