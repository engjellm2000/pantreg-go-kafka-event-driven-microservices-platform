import assert from "node:assert/strict";
import test from "node:test";
import { isListingId } from "./listing-id.ts";

test("accepts catalog-generated listing IDs", () => {
  assert.equal(isListingId("07cf668a74e9722db897f46930089ee0"), true);
  assert.equal(isListingId("07cf668a-74e9-4722-8b89-7f46930089ee"), true);
});

test("rejects path traversal and malformed IDs", () => {
  for (const value of ["", "../admin", "07CF668A74E9722DB897F46930089EE0", "07cf668a74e9722db897f46930089ee", "abc/def"]) {
    assert.equal(isListingId(value), false, value);
  }
});
