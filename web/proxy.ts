import { NextResponse, type NextRequest } from "next/server";

const correlationPattern = /^[A-Za-z0-9._:-]{1,128}$/;
const tracePattern = /^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$/;

function hex(size: number) {
  const bytes = crypto.getRandomValues(new Uint8Array(size));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
}

export function proxy(request: NextRequest) {
  const incomingCorrelation = request.headers.get("x-correlation-id") ?? "";
  const correlationId = correlationPattern.test(incomingCorrelation)
    ? incomingCorrelation
    : hex(16);
  const incomingTrace = request.headers.get("traceparent") ?? "";
  let traceparent = `00-${hex(16)}-${hex(8)}-01`;
  if (tracePattern.test(incomingTrace)) {
    const parts = incomingTrace.split("-");
    traceparent = `00-${parts[1]}-${hex(8)}-${parts[3]}`;
  }

  const headers = new Headers(request.headers);
  headers.set("x-correlation-id", correlationId);
  headers.set("traceparent", traceparent);

  const response = NextResponse.next({ request: { headers } });
  response.headers.set("x-correlation-id", correlationId);
  response.headers.set("traceparent", traceparent);
  return response;
}

export const config = {
  matcher: "/api/:path*",
};
