import { isIP } from "node:net";

/**
 * Copies request-scoped headers onto an outbound gateway request:
 * correlation/trace IDs and the real client address.
 *
 * The gateway applies per-client rate limits. Without the client address every
 * shopper would share the storefront server's IP and therefore one limit.
 */
export function applyCorrelationHeaders(request: Request, headers: Headers) {
  const correlationId = request.headers.get("x-correlation-id");
  const traceparent = request.headers.get("traceparent");
  if (correlationId) headers.set("x-correlation-id", correlationId);
  if (traceparent) headers.set("traceparent", traceparent);
  const client = clientAddress(request.headers.get("x-forwarded-for"), trustedProxyHops());
  if (client) headers.set("x-forwarded-for", client);
}

/**
 * Number of reverse proxies in front of this server that append to
 * X-Forwarded-For (e.g. 1 for a single TLS load balancer). Entries to the left
 * of the address those proxies recorded are client-controlled and ignored.
 */
export function trustedProxyHops(): number {
  const parsed = Number(process.env.TRUSTED_PROXY_HOPS ?? "1");
  return Number.isInteger(parsed) && parsed >= 1 && parsed <= 10 ? parsed : 1;
}

/**
 * Returns the address recorded by the outermost trusted proxy, or null when
 * the header is absent, too short, or not an IP address.
 */
export function clientAddress(forwardedFor: string | null, hops: number): string | null {
  if (!forwardedFor) return null;
  const chain = forwardedFor.split(",").map((part) => part.trim()).filter(Boolean);
  if (chain.length === 0 || chain.length > 32) return null;
  const candidate = chain[Math.max(0, chain.length - hops)];
  const unwrapped = candidate.startsWith("::ffff:") && isIP(candidate.slice(7)) === 4 ? candidate.slice(7) : candidate;
  return isIP(unwrapped) ? unwrapped : null;
}
