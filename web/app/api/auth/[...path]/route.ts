import { readLimitedRequestText } from "../../request-limits";
import { applyCorrelationHeaders } from "../../correlation";

const allowed = new Set(["register", "verify-email", "login", "lookup", "logout", "me", "profile", "preferences", "password", "addresses", "oauth/providers",
  "password/forgot", "password/reset", "verify-email/resend", "export", "account/delete", "mfa/setup", "mfa/enable", "mfa/disable"]);
const identityRequestTimeoutMs = 28_000;

function allowedAction(action: string) {
  if (allowed.has(action)) return true;
  const addressId = /^addresses\/[A-Za-z0-9-]{1,80}$/.exec(action);
  const oauthAction = /^oauth\/(?:google|facebook|apple)\/(?:start|callback)$/.exec(action);
  return addressId !== null || oauthAction !== null;
}

async function forward(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  const action = path.join("/");
  if (!allowedAction(action)) return Response.json({ error: "not found" }, { status: 404 });

  const headers = new Headers();
  const contentType = request.headers.get("content-type");
  const cookie = request.headers.get("cookie");
  if (contentType) headers.set("content-type", contentType);
  if (cookie) headers.set("cookie", cookie);
  applyCorrelationHeaders(request, headers);
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    let requestText: string | undefined;
    if (request.method !== "GET") {
      const limited = await readLimitedRequestText(request);
      if (!limited.ok) return Response.json({ error: limited.error }, { status: limited.status });
      requestText = limited.text;
    }
    const timeout = AbortSignal.timeout(identityRequestTimeoutMs);
    const signal = request.method === "GET" ? AbortSignal.any([request.signal, timeout]) : timeout;
    const target = new URL(`${gateway}/v1/auth/${action}`);
    target.search = new URL(request.url).search;
    const response = await fetch(target, {
      method: request.method,
      headers,
      body: request.method === "GET" ? undefined : requestText,
      cache: "no-store",
      redirect: "manual",
      signal,
    });
    const responseHeaders = new Headers();
    const contentType = response.headers.get("content-type");
    const location = response.headers.get("location");
    const disposition = response.headers.get("content-disposition");
    if (contentType) responseHeaders.set("content-type", contentType);
    if (location) responseHeaders.set("location", location);
    if (disposition) responseHeaders.set("content-disposition", disposition);
    for (const setCookie of response.headers.getSetCookie()) responseHeaders.append("set-cookie", setCookie);
    if (response.headers.getSetCookie().length === 0) {
      const setCookie = response.headers.get("set-cookie");
      if (setCookie) responseHeaders.set("set-cookie", setCookie);
    }
    responseHeaders.set("cache-control", "no-store");
    const responseBody = response.status === 204 || response.status === 304 ? null : await response.text();
    return new Response(responseBody, { status: response.status, headers: responseHeaders });
  } catch {
    return Response.json({ error: "Identity service is temporarily unavailable." }, { status: 503 });
  }
}

export async function GET(request: Request, context: { params: Promise<{ path: string[] }> }) { return forward(request, context); }
export async function POST(request: Request, context: { params: Promise<{ path: string[] }> }) { return forward(request, context); }
export async function PUT(request: Request, context: { params: Promise<{ path: string[] }> }) { return forward(request, context); }
export async function DELETE(request: Request, context: { params: Promise<{ path: string[] }> }) { return forward(request, context); }
