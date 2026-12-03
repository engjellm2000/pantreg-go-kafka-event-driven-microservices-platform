import assert from "node:assert/strict";
import test from "node:test";
import { cn, variants } from "./cn.ts";

test("cn joins truthy class names and lets a later Tailwind class win", () => {
  assert.equal(cn("a", false, null, undefined, 0, ["b", ["c"]], { d: true, e: false }), "a 0 b c d");
  assert.equal(cn("h-10 px-4", "h-12"), "px-4 h-12");
});

test("variants picks options, applies defaults and compound rules", () => {
  const button = variants("base", {
    variants: {
      variant: { primary: "bg-primary", link: "text-link h-10" },
      size: { md: "h-10", lg: "h-12" },
      block: { true: "w-full" },
    },
    compoundVariants: [{ variant: "link", className: "h-auto" }],
    defaultVariants: { variant: "primary", size: "md" },
  });
  assert.equal(button(), "base bg-primary h-10");
  assert.equal(button({ size: "lg", block: true }), "base bg-primary h-12 w-full");
  assert.equal(button({ block: false }), "base bg-primary h-10");
  assert.equal(button({ variant: "link", size: undefined }), "base text-link h-10 h-10 h-auto");
  assert.equal(button({ size: null }), "base bg-primary");
});
