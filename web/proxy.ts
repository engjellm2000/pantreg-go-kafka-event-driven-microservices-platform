import { NextResponse, type NextRequest } from "next/server";
import { categoryHref, categoryPathFromSlugs, categorySlug } from "./app/category-tree";
import { isCrossSiteWrite } from "./app/cross-site";

const correlationPattern = /^[A-Za-z0-9._:-]{1,128}$/;
const tracePattern = /^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$/;

function hex(size: number) {
  const bytes = crypto.getRandomValues(new Uint8Array(size));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
}

export function proxy(request: NextRequest) {
  // Old category links (/search?category=...) move to the cacheable path URL.
  // Only a bare category filter redirects; refined searches stay on /search.
  // Next answers 500 when a dynamic segment has malformed percent-encoding.
  if (request.nextUrl.pathname.startsWith("/products/") || request.nextUrl.pathname.startsWith("/merchants/")) {
    try {
      request.nextUrl.pathname.split("/").forEach((part) => decodeURIComponent(part));
    } catch {
      return new NextResponse("Bad Request", { status: 400 });
    }
    return NextResponse.next();
  }

  // One URL (and one cache entry) per category: /c/Teknologji and
  // /c/fëmijë-bebe redirect to their lowercase, unaccented slugs.
  if (request.nextUrl.pathname.startsWith("/c/")) {
    const raw = request.nextUrl.pathname.slice(3).split("/").filter(Boolean);
    let decoded: string[];
    try {
      decoded = raw.map((part) => decodeURIComponent(part));
    } catch {
      // Malformed percent-encoding; Next would otherwise answer 500.
      return new NextResponse("Bad Request", { status: 400 });
    }
    const normalized = decoded.map(categorySlug);
    if (normalized.join("/") !== raw.join("/") && categoryPathFromSlugs(normalized)) {
      const target = new URL(`/c/${normalized.join("/")}`, request.url);
      target.search = request.nextUrl.search;
      return NextResponse.redirect(target, 308);
    }
    return NextResponse.next();
  }

  if (request.nextUrl.pathname === "/search") {
    const params = request.nextUrl.searchParams;
    const category = params.get("category") ?? "";
    if (category && [...params.keys()].every((key) => key === "category")) {
      const target = categoryHref(category);
      if (target.startsWith("/c/")) return NextResponse.redirect(new URL(target, request.url), 308);
    }
    return NextResponse.next();
  }

  // Storefront API writes are refused when a browser sends them from another
  // site (the session cookie would otherwise ride along).
  if (isCrossSiteWrite(request.method, request.headers, request.url, process.env.APP_PUBLIC_URL)) {
    return NextResponse.json({ error: "Kërkesa u refuzua." }, { status: 403 });
  }

  const incomingCorrelation = request.headers.get("x-correlation-id") ?? "";
  const correlationId = correlationPattern.test(incomingCorrelation)
    ? incomingCorrelation
    : hex(16);
  const incomingTrace = request.headers.get("traceparent") ?? "";
  // A new trace uses the correlation ID as its trace ID, so the request, the
  // services it calls and the Kafka saga steps it starts share one trace.
  let traceparent = `00-${/^[0-9a-f]{32}$/.test(correlationId) ? correlationId : hex(16)}-${hex(8)}-01`;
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
  matcher: ["/api/:path*", "/search", "/c/:path*", "/products/:path*", "/merchants/:path*"],
};
