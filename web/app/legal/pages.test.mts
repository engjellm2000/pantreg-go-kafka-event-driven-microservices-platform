import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { legalPages } from "./legal-pages.ts";

test("the footer lists the six legal and help pages", () => {
  assert.deepEqual(legalPages.map((page) => page.href), [
    "/kushtet", "/privatesia", "/kthimet", "/kushtet-per-shitesit", "/ndihme", "/kontakt",
  ]);
});

test("each page exists, exports metadata under its footer title and names itself canonical", async () => {
  for (const { href, title } of legalPages) {
    const source = await readFile(new URL(`..${href}/page.tsx`, import.meta.url), "utf8");
    assert.match(source, /export const metadata\b/, href);
    assert.ok(source.includes(`canonical: "${href}"`), `${href} canonical`);
    assert.ok(source.includes(`title: "${title}"`), `${href} title`);
  }
});
