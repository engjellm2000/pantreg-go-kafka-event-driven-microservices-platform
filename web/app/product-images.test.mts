import assert from "node:assert/strict";
import test from "node:test";
import { safeProductImageUrls, safeProductPhotos } from "./product-images.ts";

test("descriptions stay with their photos when an address is dropped", () => {
  const photos = safeProductPhotos(
    ["http://insecure.example/a.jpg", "https://cdn.example/b.jpg", "https://cdn.example/b.jpg", "/media/products/s1/abcdefgh.webp"],
    ["dropped", "  Nga para ", "duplicate", "Nga pas"],
  );
  assert.deepEqual(photos, [
    { url: "https://cdn.example/b.jpg", alt: "Nga para" },
    { url: "/media/products/s1/abcdefgh.webp", alt: "Nga pas" },
  ]);
});

test("missing or non-text descriptions become empty", () => {
  assert.deepEqual(safeProductPhotos(["https://cdn.example/a.jpg", "https://cdn.example/b.jpg"], [42]), [
    { url: "https://cdn.example/a.jpg", alt: "" },
    { url: "https://cdn.example/b.jpg", alt: "" },
  ]);
  assert.deepEqual(safeProductImageUrls(["https://cdn.example/a.jpg", "javascript:alert(1)"]), ["https://cdn.example/a.jpg"]);
});
