import { test } from "node:test";
import assert from "node:assert/strict";
import { resolveAdminRoute } from "./admin-routes.ts";

const upstream = (method: string, path: string, query?: string) =>
  resolveAdminRoute(method, path.split("/"), query === undefined ? undefined : new URLSearchParams(query))?.upstream;

test("console reads map to their services", () => {
  assert.deepEqual(resolveAdminRoute("GET", ["orders"]), { upstream: "/v1/admin/orders", bodyLimit: 0 });
  assert.equal(upstream("GET", "orders/summary"), "/v1/admin/orders/summary");
  assert.equal(upstream("GET", "orders/ord_12-AB"), "/v1/admin/orders/ord_12-AB");
  assert.equal(upstream("GET", "fraud/cases"), "/v1/admin/fraud/cases");
  assert.equal(upstream("GET", "shipments"), "/v1/admin/shipments");
  assert.equal(upstream("GET", "payouts"), "/v1/admin/payouts");
  assert.equal(upstream("GET", "audit"), "/v1/admin/audit");
  assert.equal(upstream("GET", "sellers"), "/v1/admin/sellers");
  assert.equal(upstream("GET", "sellers/s1"), "/v1/admin/sellers/s1");
  assert.equal(upstream("GET", "settlements/balances"), "/v1/settlements/balances");
  assert.equal(upstream("GET", "commissions"), "/v1/commissions");
  assert.equal(upstream("GET", "homepage"), "/v1/admin/homepage");
  assert.equal(upstream("GET", "products"), "/v1/admin/products");
  assert.equal(upstream("GET", "reviews"), "/v1/admin/reviews");
});

test("console actions keep their method and body limit", () => {
  assert.deepEqual(resolveAdminRoute("POST", ["fraud", "cases", "o1", "decision"]), { upstream: "/v1/admin/fraud/cases/o1/decision", bodyLimit: 32 * 1024 });
  assert.equal(upstream("POST", "payouts"), "/v1/admin/payouts");
  assert.equal(upstream("POST", "payouts/p1/paid"), "/v1/admin/payouts/p1/paid");
  assert.equal(upstream("POST", "payouts/p1/cancel"), "/v1/admin/payouts/p1/cancel");
  for (const action of ["approve", "suspend", "reinstate"]) assert.equal(upstream("POST", `sellers/s1/${action}`), `/v1/admin/sellers/s1/${action}`);
  for (const action of ["approve", "reject"]) assert.equal(upstream("POST", `products/p1/${action}`), `/v1/admin/products/p1/${action}`);
  assert.equal(upstream("PATCH", "shipments/sh1/status"), "/v1/admin/shipments/sh1/status");
  assert.equal(upstream("POST", "homepage/publish"), "/v1/admin/homepage/publish");
  assert.deepEqual(resolveAdminRoute("PUT", ["homepage", "draft"]), { upstream: "/v1/admin/homepage/draft", bodyLimit: 128 * 1024 });
});

test("review decisions become the reviews service's PATCH", () => {
  assert.deepEqual(resolveAdminRoute("POST", ["reviews", "r1", "approve"]),
    { upstream: "/v1/admin/reviews/r1", bodyLimit: 0, method: "PATCH", body: JSON.stringify({ status: "APPROVED" }) });
  assert.equal(resolveAdminRoute("POST", ["reviews", "r1", "reject"])?.body, JSON.stringify({ status: "REJECTED" }));
});

test("unknown paths, wrong methods and malformed ids are refused", () => {
  for (const [method, path] of [
    ["GET", []], ["GET", ["secrets"]], ["GET", ["orders", "o1", "extra"]], ["GET", ["orders", "../x"]],
    ["GET", ["orders", "a b"]], ["GET", ["orders", "x".repeat(129)]], ["GET", ["orders", ""]], ["DELETE", ["orders"]],
    ["POST", ["orders"]], ["POST", ["sellers", "s1", "delete"]], ["GET", ["payouts", "p1", "paid"]],
    ["PATCH", ["shipments", "sh/1", "status"]], ["POST", ["reviews", "r1", "hide"]],
  ] as const) {
    assert.equal(resolveAdminRoute(method, [...path]), null, `${method} ${path.join("/")}`);
  }
});

test("only known query keys pass, and only for reads", () => {
  assert.equal(upstream("GET", "orders", "q=ana%20b&status=PAID&debug=1&cursor=abc"), "/v1/admin/orders?q=ana+b&status=PAID&cursor=abc");
  assert.equal(upstream("GET", "audit", "actor=a&action=payout.paid&targetType=payout&targetId=p1&limit=9"),
    "/v1/admin/audit?actor=a&action=payout.paid&targetType=payout&targetId=p1");
  assert.equal(upstream("GET", "payouts", "sellerId=s1&status=CREATED"), "/v1/admin/payouts?sellerId=s1&status=CREATED");
  assert.equal(upstream("GET", "shipments", ""), "/v1/admin/shipments");
  assert.equal(upstream("POST", "payouts", "status=CREATED"), "/v1/admin/payouts");
});
