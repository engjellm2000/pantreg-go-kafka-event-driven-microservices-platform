// IBAN validation and masking; the same rules as platform/iban in Go.

// Each country's IBAN length from the SWIFT IBAN registry.
const lengths: Record<string, number> = {
  AD: 24, AE: 23, AL: 28, AT: 20, AZ: 28, BA: 20, BE: 16, BG: 22, BH: 22, BI: 27,
  BR: 29, BY: 28, CH: 21, CR: 22, CY: 28, CZ: 24, DE: 22, DJ: 27, DK: 18, DO: 28,
  EE: 20, EG: 29, ES: 24, FI: 18, FK: 18, FO: 18, FR: 27, GB: 22, GE: 22, GI: 23,
  GL: 18, GR: 27, GT: 28, HN: 28, HR: 21, HU: 28, IE: 22, IL: 23, IQ: 23, IS: 26,
  IT: 27, JO: 30, KW: 30, KZ: 20, LB: 28, LC: 32, LI: 21, LT: 20, LU: 20, LV: 21,
  LY: 25, MC: 27, MD: 24, ME: 22, MK: 19, MN: 20, MR: 27, MT: 31, MU: 30, NI: 28,
  NL: 18, NO: 15, OM: 23, PK: 24, PL: 28, PS: 29, PT: 25, QA: 29, RO: 24, RS: 22,
  RU: 33, SA: 24, SC: 31, SD: 18, SE: 24, SI: 19, SK: 24, SM: 27, SO: 23, ST: 25,
  SV: 28, TL: 23, TN: 24, TR: 26, UA: 29, VA: 22, VG: 24, XK: 20, YE: 30,
};

/** Removes whitespace (including non-breaking spaces) and upper-cases. */
export function normalizeIban(raw: string): string {
  return raw.replace(/\s+/gu, "").toUpperCase();
}

/** A registered country's IBAN with the right length and mod-97 checksum. */
export function isValidIban(raw: string): boolean {
  const value = normalizeIban(raw);
  if (!/^[A-Z]{2}[0-9]{2}[A-Z0-9]+$/.test(value) || lengths[value.slice(0, 2)] !== value.length) return false;
  let remainder = 0;
  for (const character of value.slice(4) + value.slice(0, 4)) {
    const code = character.charCodeAt(0);
    remainder = code >= 65 ? (remainder * 100 + code - 55) % 97 : (remainder * 10 + code - 48) % 97;
  }
  return remainder === 1;
}

/** Shows the country, check digits and last four characters only. */
export function maskIban(normalized: string): string {
  if (normalized.length <= 8) return normalized;
  const groups = Math.ceil((normalized.length - 8) / 4);
  return [normalized.slice(0, 4), ...Array.from({ length: groups }, () => "••••"), normalized.slice(-4)].join(" ");
}

/** An IBAN in groups of four, the way banks print it: "XK05 1212 0123 4567 8906". */
export function formatIban(normalized: string): string {
  return normalized.replace(/(.{4})(?=.)/g, "$1 ");
}
