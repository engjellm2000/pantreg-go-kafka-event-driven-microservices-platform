import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { returnDeadline, returnReasonLabel, returnRefusalMessage, returnStatusLabel, returnWindowClosedError, returnWindowDays } from "./return-requests.ts";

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

test("refundAccountProblem accepts a spaced lower-case IBAN and a holder name", async () => {
  const { refundAccountProblem } = await import("./return-requests.ts");
  assert.equal(refundAccountProblem("xk05 1212 0123 4567 8906", "Arta Krasniqi"), "");
});

test("refundAccountProblem explains a wrong IBAN or a missing holder", async () => {
  const { refundAccountProblem } = await import("./return-requests.ts");
  assert.match(refundAccountProblem("XK05 1212 0123 4567 8907", "Arta Krasniqi"), /IBAN/);
  assert.match(refundAccountProblem("", "Arta Krasniqi"), /IBAN/);
  assert.match(refundAccountProblem("XK051212012345678906", " A "), /mbajtës/);
});

test("refundAccountSummary shows only the last four digits", async () => {
  const { refundAccountSummary } = await import("./return-requests.ts");
  assert.equal(refundAccountSummary("8906"), "IBAN •••• 8906");
});

// The returns page and messages print this figure; fulfilment enforces it.
test("the return window matches the one fulfilment enforces", async () => {
  const fulfilment = await readFile(new URL("../../services/fulfilment/cmd/fulfilment/main.go", import.meta.url), "utf8");
  const days = fulfilment.match(/const returnWindow = (\d+) \* 24 \* time\.Hour/);
  assert.ok(days, "returnWindow not found in fulfilment");
  assert.equal(returnWindowDays, Number(days[1]));
  assert.match(returnRefusalMessage(409, returnWindowClosedError), new RegExp(`${returnWindowDays}-ditor`));
});
