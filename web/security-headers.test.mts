import assert from "node:assert/strict";
import test from "node:test";
import nextConfig from "./next.config.mjs";

async function contentSecurityPolicyFor(environment: string) {
  const originalEnvironment = process.env.NODE_ENV;
  process.env.NODE_ENV = environment;
  try {
    const routes = await nextConfig.headers();
    const securityHeaders = routes.find((route) => route.source === "/(.*)")?.headers ?? [];
    return securityHeaders.find((header) => header.key === "Content-Security-Policy")?.value ?? "";
  } finally {
    if (originalEnvironment === undefined) {
      delete process.env.NODE_ENV;
    } else {
      process.env.NODE_ENV = originalEnvironment;
    }
  }
}

test("production CSP does not allow eval", async () => {
  const policy = await contentSecurityPolicyFor("production");
  assert.match(policy, /script-src 'self' 'unsafe-inline'/);
  assert.doesNotMatch(policy, /'unsafe-eval'/);
});

test("development CSP allows the eval required by the dev server", async () => {
  const policy = await contentSecurityPolicyFor("development");
  assert.match(policy, /script-src 'self' 'unsafe-inline' 'unsafe-eval'/);
});
