import assert from "node:assert/strict";
import test from "node:test";
import {
  categoryHref,
  categoryOptionsFromFacets,
  categoryPathFromSlugs,
  categorySlug,
  categoryPathMatches,
  categorySegments,
  flattenCategoryTree,
  leafCategoryOptions,
  stockedCategoryTree,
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

test("category slugs drop diacritics and ampersands", () => {
  assert.equal(categorySlug("Bukuri & kujdes"), "bukuri-kujdes");
  assert.equal(categorySlug("Fëmijë & bebe"), "femije-bebe");
  assert.equal(categorySlug("Shtëpi & kuzhinë"), "shtepi-kuzhine");
  assert.equal(categorySlug("Karikues & kabllo"), "karikues-kabllo");
});

test("every taxonomy path round-trips through its category URL", () => {
  for (const { path } of flattenCategoryTree()) {
    const href = categoryHref(path);
    assert.match(href, /^\/c\/[a-z0-9-]+(\/[a-z0-9-]+)*$/, path);
    assert.equal(categoryPathFromSlugs(href.slice(3).split("/")), path);
  }
});

test("unknown category slugs and paths are rejected or fall back to search", () => {
  assert.equal(categoryPathFromSlugs(["teknologji", "nuk-ekziston"]), null);
  assert.equal(categoryPathFromSlugs([]), null);
  assert.equal(categoryHref("Kategori e panjohur"), "/search?category=Kategori%20e%20panjohur");
  assert.equal(categoryHref(""), "/search");
});

test("stockedCategoryTree keeps only categories with products", () => {
  const tree = [
    { name: "Teknologji", children: [{ name: "Telefona", children: [{ name: "iPhone" }, { name: "Android" }] }, { name: "Tableta" }] },
    { name: "Modë", children: [{ name: "Veshje" }] },
  ];
  assert.deepEqual(stockedCategoryTree([{ value: "Teknologji > Telefona > iPhone", count: 2 }], tree), [
    { name: "Teknologji", children: [{ name: "Telefona", children: [{ name: "iPhone" }] }] },
  ]);
  assert.deepEqual(stockedCategoryTree([], tree), []);
});
