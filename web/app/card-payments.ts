import { cache } from "react";

/**
 * Whether card payment through Raiffeisen is live, for the pages that mention
 * it. Payments reports it once the bank's credentials are configured; until
 * then the storefront speaks only of paying on delivery, so it never promises
 * a payment method that checkout cannot offer. Cached for a minute; false when
 * Payments cannot be reached.
 */
export const loadCardPayments = cache(async (): Promise<boolean> => {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const response = await fetch(`${gateway}/v1/payments/providers`, {
      next: { revalidate: 60 },
      signal: AbortSignal.timeout(3_000),
    });
    if (!response.ok) return false;
    const providers: unknown = await response.json();
    return typeof providers === "object" && providers !== null &&
      (providers as Record<string, unknown>).raiffeisen === true;
  } catch {
    return false;
  }
});
