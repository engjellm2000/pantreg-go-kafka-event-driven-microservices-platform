// The largest payout the console accepts in one go: 9.999.999,99 €.
const maxMinor = 999_999_999;

/** Euros typed by staff ("15", "15,5", "15.50") in cents; null for anything else or zero. */
export function parseAmountMinor(input: string): number | null {
  const normalized = input.trim().replace(",", ".");
  if (!/^\d{1,7}(?:\.\d{1,2})?$/.test(normalized)) return null;
  const [whole, fraction = ""] = normalized.split(".");
  const minor = Number(whole) * 100 + Number(fraction.padEnd(2, "0"));
  return minor > 0 && minor <= maxMinor ? minor : null;
}

/** Cents as staff would type them back: 123456 → "1234,56". */
export function amountInput(minor: number): string {
  return `${Math.floor(minor / 100)},${String(minor % 100).padStart(2, "0")}`;
}

type Owed = { availableMinor: number; pendingMinor: number };

/** Sort order for shop balances: what can be paid now first, then the most still on hold. */
export function byAmountOwed(a: Owed, b: Owed): number {
  return b.availableMinor - a.availableMinor || b.pendingMinor - a.pendingMinor;
}
