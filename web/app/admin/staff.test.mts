import { test } from "node:test";
import assert from "node:assert/strict";
import { allowed, capCount, gateFrom, isStaff, sections, sectionsFor } from "./staff.ts";

const hrefs = (role: string) => sectionsFor(role).map((section) => section.href);

test("warehouse staff see the overview, shipments and returns", () => {
  assert.deepEqual(hrefs("WAREHOUSE_AGENT"), ["/admin", "/admin/shipments", "/admin/returns"]);
});

test("finance staff see the overview, orders, returns, refunds and payouts", () => {
  assert.deepEqual(hrefs("FINANCE_AGENT"), ["/admin", "/admin/orders", "/admin/returns", "/admin/refunds", "/admin/payouts"]);
});

test("support staff see the overview, orders, shipments, returns and reviews", () => {
  assert.deepEqual(hrefs("SUPPORT_AGENT"), ["/admin", "/admin/orders", "/admin/shipments", "/admin/returns", "/admin/reviews"]);
});

test("administrators see all fourteen sections", () => {
  assert.equal(sections.length, 14);
  assert.deepEqual(hrefs("ADMIN"), sections.map((section) => section.href));
  assert.deepEqual(hrefs("SUPER_ADMIN"), sections.map((section) => section.href));
});

test("customers and unknown roles are not staff and see nothing", () => {
  for (const role of ["CUSTOMER", "", "constructor", "__proto__", "admin"]) {
    assert.equal(isStaff(role), false, role);
    assert.deepEqual(sectionsFor(role), [], role);
    assert.equal(allowed(role, "overview"), false, role);
  }
  assert.equal(isStaff("WAREHOUSE_AGENT"), true);
});

test("permissions follow the shared role table", () => {
  assert.equal(allowed("FINANCE_AGENT", "payouts.manage"), true);
  assert.equal(allowed("SUPPORT_AGENT", "refunds.manage"), false);
  assert.equal(allowed("SUPPORT_AGENT", "fraud.decide"), false);
  assert.equal(allowed("WAREHOUSE_AGENT", "shipments.move"), true);
});

test("a signed-out visitor is anonymous", () => {
  assert.deepEqual(gateFrom(401, null), { state: "anonymous" });
});

test("mfa staff are sent to enrol", () => {
  assert.deepEqual(gateFrom(200, { role: "FINANCE_AGENT", email: "fin@pantreg.example", displayName: "Fina", mfaRequired: true }),
    { state: "mfa", email: "fin@pantreg.example" });
});

test("staff with two-step sign-in reach the console", () => {
  assert.deepEqual(gateFrom(200, { role: "ADMIN", email: "ana@pantreg.example", displayName: "Ana", mfaRequired: false }),
    { state: "staff", role: "ADMIN", email: "ana@pantreg.example", displayName: "Ana" });
});

test("customers and malformed answers are customers; outages are not", () => {
  assert.deepEqual(gateFrom(200, { role: "CUSTOMER", email: "c@example.com" }), { state: "customer" });
  assert.deepEqual(gateFrom(200, "nonsense"), { state: "customer" });
  assert.deepEqual(gateFrom(200, { role: 7 }), { state: "customer" });
  assert.deepEqual(gateFrom(403, null), { state: "customer" });
  assert.deepEqual(gateFrom(503, null), { state: "unavailable" });
});

test("badge counts stop at 50+", () => {
  assert.equal(capCount(0, false), 0);
  assert.equal(capCount(50, false), 50);
  assert.equal(capCount(50, true), "50+");
  assert.equal(capCount(51, false), "50+");
});
