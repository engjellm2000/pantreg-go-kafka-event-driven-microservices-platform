import assert from "node:assert/strict";
import test from "node:test";
import { returnReasonLabel, returnStatusLabel } from "./return-requests.ts";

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
