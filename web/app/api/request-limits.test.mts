import assert from "node:assert/strict";
import test from "node:test";
import { readLimitedRequestText, requestBodyLimit } from "./request-limits.ts";

test("accepts a request body at the configured limit", async () => {
  const body = "x".repeat(requestBodyLimit);
  const request = new Request("http://localhost/api/test", {
    method: "POST",
    body,
  });

  const result = await readLimitedRequestText(request);
  assert.equal(result.ok, true);
  if (result.ok) assert.equal(result.text.length, requestBodyLimit);
});

test("rejects a request body above the configured limit", async () => {
  const request = new Request("http://localhost/api/test", {
    method: "POST",
    body: "x".repeat(requestBodyLimit + 1),
  });

  const result = await readLimitedRequestText(request);
  assert.deepEqual(result, {
    ok: false,
    status: 413,
    error: "The request is too large.",
  });
});

test("rejects oversized declared content-length before reading the body", async () => {
  const request = new Request("http://localhost/api/test", {
    method: "POST",
    headers: { "content-length": String(requestBodyLimit + 1) },
  });

  const result = await readLimitedRequestText(request);
  assert.equal(result.ok, false);
  if (!result.ok) assert.equal(result.status, 413);
});
