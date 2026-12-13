import assert from "node:assert/strict";
import test from "node:test";
import { productLabel, uniqueProductIds } from "./shipment-lines.ts";

test("uniqueProductIds lists each product in the shipments once, in first-seen order", () => {
  const shipments = [
    { lines: [{ productId: "p1" }, { productId: "p2" }] },
    { lines: [{ productId: "p2" }, { productId: "p3" }] },
    { lines: [] },
  ];
  assert.deepEqual(uniqueProductIds(shipments), ["p1", "p2", "p3"]);
});

test("productLabel shows the product's name, and its ID only while the name is unknown", () => {
  assert.equal(productLabel("9e7437db", { "9e7437db": "Filxhan qeramike test" }), "Filxhan qeramike test");
  assert.equal(productLabel("9e7437db", {}), "9e7437db");
  assert.equal(productLabel("9e7437db", { "9e7437db": "" }), "9e7437db");
});
