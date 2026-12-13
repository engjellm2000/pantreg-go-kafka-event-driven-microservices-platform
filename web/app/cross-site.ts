// Cross-site request forgery guard for the storefront's API routes.
//
// Browsers send Sec-Fetch-Site on every request, and Origin on writes; a
// request carrying neither did not come from a browser page, so it cannot be
// a forgery and is allowed (scripts and smoke tests rely on that).

const safeMethods = new Set(["GET", "HEAD", "OPTIONS"]);

function originOf(value: string | undefined | null): string | null {
  if (!value) return null;
  try {
    return new URL(value).origin;
  } catch {
    return null;
  }
}

/**
 * Reports whether a request is a write that a browser sent from another site.
 * `publicUrl` is the storefront's public address (APP_PUBLIC_URL); behind a
 * proxy the request URL carries an internal host, so the public origin and
 * the forwarded host are accepted as the storefront's own.
 */
export function isCrossSiteWrite(method: string, headers: Headers, requestUrl: string, publicUrl: string | undefined): boolean {
  if (safeMethods.has(method.toUpperCase())) return false;

  const fetchSite = headers.get("sec-fetch-site");
  if (fetchSite) return fetchSite !== "same-origin" && fetchSite !== "none";

  const origin = headers.get("origin");
  if (!origin) return false;

  const own = new Set<string>();
  const publicOrigin = originOf(publicUrl);
  if (publicOrigin) own.add(publicOrigin);
  const requestOrigin = originOf(requestUrl);
  if (requestOrigin) own.add(requestOrigin);
  const host = headers.get("x-forwarded-host") ?? headers.get("host");
  if (host) {
    const protocol = headers.get("x-forwarded-proto") ?? (requestOrigin ? new URL(requestOrigin).protocol.replace(":", "") : "https");
    const forwarded = originOf(`${protocol.split(",")[0].trim()}://${host.split(",")[0].trim()}`);
    if (forwarded) own.add(forwarded);
  }
  return !own.has(origin);
}
