import assert from "node:assert/strict";
import test from "node:test";
import { returnDeadline, returnReasonLabel, returnRefusalMessage, returnStatusLabel, returnWindowClosedError } from "./return-requests.ts";

test("every return status has an Albanian label, including a received return", () => {
  assert.equal(returnStatusLabel("REQUESTED"), "Në shqyrtim");
  assert.equal(returnStatusLabel("APPROVED"), "Kthimi u miratua");
  assert.equal(returnStatusLabel("REJECTED"), "Kërkesa u refuzua");
  assert.equal(returnStatusLabel("RECEIVED"), "Produkti u pranua");
});

test("return reasons are labelled and unknown codes pass through", () => {
  assert.equal(returnReasonLabel("DAMAGED"), "Artikulli është dëmtuar");
  assert.equal(returnReasonLabel("SOMETHING_NEW"), "SOMETHING_NEW");
});

test("the return deadline is open before returnBy and closed from it", () => {
  const returnBy = "2026-12-16T12:00:00Z";
  const open = returnDeadline(returnBy, Date.parse("2026-12-16T11:59:00Z"));
  assert.equal(open?.open, true);
  assert.match(open?.text ?? "", /^Mund të kërkosh kthim deri më .*2026/);
  const closed = returnDeadline(returnBy, Date.parse("2026-12-16T12:00:00Z"));
  assert.equal(closed?.open, false);
  assert.match(closed?.text ?? "", /^Afati 14-ditor për kthim mbaroi më .*2026/);
  assert.equal(returnDeadline(undefined), null);
  assert.equal(returnDeadline("not a date"), null);
});

test("a refusal after the window says so", () => {
  assert.equal(returnRefusalMessage(409, returnWindowClosedError), "Afati 14-ditor për kthim ka kaluar.");
  assert.match(returnRefusalMessage(409, "this order already has an active return request"), /kërkesë aktive/);
  assert.equal(returnRefusalMessage(500), "");
});
