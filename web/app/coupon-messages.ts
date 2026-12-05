/**
 * Shopper-facing Albanian text for the pricing service's coupon errors, which
 * arrive in English. Matched on the message prefix; anything unknown keeps a
 * generic coupon message instead of English text.
 */
const couponMessages: [prefix: string, text: string][] = [
  ["coupon code was not found", "Ky kod kuponi nuk ekziston."],
  ["coupon code is invalid", "Kodi i kuponit nuk është i vlefshëm."],
  ["you have already used this coupon", "E ke përdorur tashmë këtë kupon."],
  ["sign in to use this coupon", "Hyr në llogarinë tënde për ta përdorur këtë kupon."],
  ["this coupon belongs to another account", "Ky kupon i përket një llogarie tjetër."],
  ["coupon is no longer available", "Kuponi nuk është më i disponueshëm. Hiqe dhe vazhdo pa të."],
  ["coupon is not valid for this order: minimum order not reached", "Kuponi kërkon një porosi më të madhe."],
  ["coupon is not valid for this order: currency differs", "Kuponi nuk vlen për këtë monedhë."],
  ["coupon is not valid for this order", "Kuponi nuk vlen për këtë porosi: ka skaduar, nuk ka nisur ende ose është përdorur plotësisht."],
];

/** Returns Albanian text for a coupon error, or null if it is not one. */
export function couponMessage(error: string | undefined | null): string | null {
  if (!error) return null;
  const normalized = error.trim().toLowerCase();
  for (const [prefix, text] of couponMessages) {
    if (normalized.startsWith(prefix)) return text;
  }
  return normalized.includes("coupon") ? "Kuponi nuk mund të aplikohet tani." : null;
}
