import assert from "node:assert/strict";
import test from "node:test";
import {
  categoryOptionsFromFacets,
  categoryPathMatches,
  categorySegments,
  flattenCategoryTree,
  leafCategoryOptions,
} from "./category-tree.ts";

test("category paths parse and match only exact descendants", () => {
  assert.deepEqual(categorySegments(" Teknologji > Kompjuterë > Laptopë "), [
    "Teknologji",
    "Kompjuterë",
    "Laptopë",
  ]);
  assert.equal(categoryPathMatches("Teknologji > Kompjuterë > Laptopë", "Teknologji"), true);
  assert.equal(categoryPathMatches("Teknologji > Kompjuterë > Laptopë", "Teknologji > Kompjuterë"), true);
  assert.equal(categoryPathMatches("Teknologji > Telefona > iPhone", "Teknologji > Telef"), false);
});

test("taxonomy paths fit the catalog category limit and leaf choices are unique", () => {
  const paths = flattenCategoryTree().map((option) => option.path);
  const leaves = leafCategoryOptions();

  assert.ok(paths.every((path) => path.length <= 80));
  assert.ok(leaves.length > 50);
  assert.equal(new Set(leaves.map((option) => option.path)).size, leaves.length);
});

test("category facets aggregate descendant counts and retain empty categories", () => {
  const options = categoryOptionsFromFacets([
    { value: "Teknologji > Kompjuterë > Laptopë", count: 3 },
    { value: "Teknologji > Kompjuterë > Desktopë", count: 2 },
    { value: "Bukuri & kujdes > Parfume > Parfume orientale", count: 6 },
  ]);

  assert.equal(options.find((option) => option.path === "Teknologji")?.count, 5);
  assert.equal(options.find((option) => option.path === "Teknologji > Kompjuterë")?.count, 5);
  assert.equal(options.find((option) => option.path === "Teknologji > Telefona")?.count, 0);
  assert.equal(options.find((option) => option.path === "Bukuri & kujdes")?.count, 6);
});
