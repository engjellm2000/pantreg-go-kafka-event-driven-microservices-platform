import { test } from "node:test";
import assert from "node:assert/strict";
import {
  actionLabel, auditActions, fraudReasonLabel, orderStatusLabel, paymentMethodLabel, payoutStatusLabel,
  returnStatusLabel, shipmentStatusLabel,
} from "./labels.ts";

// The activity-log actions the services record (platform/audit callers).
const recordedActions = [
  "seller.approve", "seller.suspend", "seller.reinstate", "listing.approve", "listing.reject", "listing.suspend",
  "homepage.publish", "review.moderate", "fraud.allow", "fraud.deny", "refund.card", "refund.manual",
  "return.approve", "return.reject", "return.receive", "shipment.move", "payout.create", "payout.paid",
  "payout.cancel", "coupon.create", "coupon.deactivate", "role.grant", "role.revoke",
];

test("every recorded action has a label", () => {
  for (const action of recordedActions) {
    assert.notEqual(actionLabel(action), action, action);
    assert.ok(actionLabel(action).length > 3, action);
  }
  assert.deepEqual([...auditActions].sort(), [...recordedActions].sort());
});

test("unknown codes fall back to the raw code", () => {
  assert.equal(actionLabel("payout.explode"), "payout.explode");
  assert.equal(orderStatusLabel("TELEPORTED"), "TELEPORTED");
  assert.equal(shipmentStatusLabel("LOST_AT_SEA"), "LOST_AT_SEA");
  assert.equal(returnStatusLabel("X"), "X");
  assert.equal(payoutStatusLabel("Y"), "Y");
  assert.equal(paymentMethodLabel("BARTER"), "BARTER");
  assert.equal(fraudReasonLabel("NEW_RULE"), "NEW_RULE");
  assert.equal(actionLabel("constructor"), "constructor");
});

test("fraud reasons read as plain sentences", () => {
  assert.equal(fraudReasonLabel("CUSTOMER_ORDER_VELOCITY"), "Shumë porosi nga i njëjti klient në pak kohë");
  assert.equal(fraudReasonLabel("UNUSUAL_ITEM_QUANTITY"), "Sasi e pazakontë artikujsh");
});

test("statuses and payment methods have labels", () => {
  for (const status of ["PENDING_INVENTORY", "PENDING_FRAUD_REVIEW", "PENDING_PAYMENT", "PENDING_FINANCE_APPROVAL", "CONFIRMED", "PAID", "REFUND_REQUESTED", "REFUNDED", "CANCELLED", "FAILED"]) {
    assert.notEqual(orderStatusLabel(status), status, status);
  }
  for (const status of ["AWAITING_PAYMENT", "READY", "DISPATCHED", "IN_TRANSIT", "DELIVERED", "CANCELLED"]) {
    assert.notEqual(shipmentStatusLabel(status), status, status);
  }
  for (const status of ["REQUESTED", "APPROVED", "REJECTED", "RECEIVED"]) assert.notEqual(returnStatusLabel(status), status, status);
  for (const status of ["CREATED", "PAID", "FAILED", "CANCELLED"]) assert.notEqual(payoutStatusLabel(status), status, status);
  assert.equal(paymentMethodLabel("COD"), "Para në dorë");
  assert.equal(paymentMethodLabel("INSTALLMENT_TEB"), "Këste me TEB");
  assert.equal(paymentMethodLabel("INSTALLMENT_PROCREDIT"), "Këste me ProCredit");
});

test("orders are shown by their short number", async () => {
  const { orderNumber } = await import("./labels.ts");
  assert.equal(orderNumber("ab12cd34ef567890"), "#AB12CD34");
});

test("statuses carry a tone for their badge", async () => {
  const { statusTone, fraudDecisionLabel } = await import("./labels.ts");
  assert.equal(statusTone("PAID"), "success");
  assert.equal(statusTone("DELIVERED"), "success");
  assert.equal(statusTone("PENDING_FRAUD_REVIEW"), "warning");
  assert.equal(statusTone("REQUESTED"), "warning");
  assert.equal(statusTone("FAILED"), "danger");
  assert.equal(statusTone("REJECTED"), "danger");
  assert.equal(statusTone("SOMETHING_NEW"), "neutral");
  assert.equal(fraudDecisionLabel("REVIEW"), "Pret shqyrtimin");
  assert.equal(fraudDecisionLabel(""), "Pa vlerësim");
});

// Mirrors validFulfilmentTransition in services/fulfilment/cmd/fulfilment/main.go.
test("shipments move only the way fulfilment allows", async () => {
  const { nextShipmentStatuses } = await import("./labels.ts");
  assert.deepEqual(nextShipmentStatuses("READY"), ["DISPATCHED"]);
  assert.deepEqual(nextShipmentStatuses("DISPATCHED"), ["IN_TRANSIT", "DELIVERED"]);
  assert.deepEqual(nextShipmentStatuses("IN_TRANSIT"), ["DELIVERED"]);
  for (const final of ["DELIVERED", "CANCELLED", "AWAITING_PAYMENT", "UNKNOWN"]) assert.deepEqual(nextShipmentStatuses(final), [], final);
});

test("activity targets link to the screen that shows them", async () => {
  const { activityTargetHref, targetTypeLabel } = await import("./labels.ts");
  assert.equal(activityTargetHref("order", "ab12cd34"), "/admin/orders/ab12cd34");
  assert.equal(activityTargetHref("order", "a/b"), "/admin/orders/a%2Fb");
  assert.equal(activityTargetHref("seller", "s1"), "/admin/sellers");
  assert.equal(activityTargetHref("payout", "p1"), "/admin/payouts");
  assert.equal(activityTargetHref("return", "r1"), "/admin/returns");
  assert.equal(activityTargetHref("coupon", "SALE10"), null);
  assert.equal(activityTargetHref("toString", "x"), null);
  assert.equal(targetTypeLabel("order"), "Porosia");
  assert.equal(targetTypeLabel("widget"), "widget");
});

test("seller statuses read in Albanian", async () => {
  const { sellerStatusLabel } = await import("./labels.ts");
  assert.equal(sellerStatusLabel("PENDING"), "Në pritje");
  assert.equal(sellerStatusLabel("APPROVED"), "I miratuar");
  assert.equal(sellerStatusLabel("SUSPENDED"), "I pezulluar");
});

test("pending and suspended shops stand out", async () => {
  const { statusTone } = await import("./labels.ts");
  assert.equal(statusTone("PENDING"), "warning");
  assert.equal(statusTone("SUSPENDED"), "danger");
});

// Albanian wording of our own: browsers without Albanian locale data fall back
// to their own language for Intl.RelativeTimeFormat("sq").
test("waitingFor says how long something has waited, in Albanian", async () => {
  const { waitingFor } = await import("./labels.ts");
  const now = Date.parse("2026-12-12T12:00:00Z");
  const ago = (ms: number) => new Date(now - ms).toISOString();
  assert.equal(waitingFor(ago(20_000), now), "pak çastesh");
  assert.equal(waitingFor(ago(60_000), now), "1 minute");
  assert.equal(waitingFor(ago(5 * 60_000), now), "5 minutash");
  assert.equal(waitingFor(ago(60 * 60_000), now), "1 ore");
  assert.equal(waitingFor(ago(21 * 60 * 60_000), now), "21 orësh");
  assert.equal(waitingFor(ago(26 * 60 * 60_000), now), "1 dite");
  assert.equal(waitingFor(ago(3 * 24 * 60 * 60_000), now), "3 ditësh");
  assert.equal(waitingFor("not a date", now), "");
  assert.equal(waitingFor(new Date(now + 60_000).toISOString(), now), "pak çastesh");
});
