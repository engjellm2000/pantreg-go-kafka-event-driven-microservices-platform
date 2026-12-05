import type { StoreProduct } from "./cart-provider";

/** Used when the seller has not set an estimate on the listing. */
export const DEFAULT_DELIVERY_DAYS = { min: 2, max: 4 } as const;
const MAX_DELIVERY_DAYS = 60;
const TIME_ZONE = "Europe/Belgrade";

export type DeliveryDays = { min: number; max: number };

type EstimateFields = Pick<StoreProduct, "estimatedDeliveryMinBusinessDays" | "estimatedDeliveryMaxBusinessDays">;

/** The seller's business-day estimate when it is valid, otherwise the default. */
export function deliveryDays(product: EstimateFields): DeliveryDays {
  const min = product.estimatedDeliveryMinBusinessDays;
  const max = product.estimatedDeliveryMaxBusinessDays;
  const valid = (value: unknown): value is number =>
    typeof value === "number" && Number.isInteger(value) && value >= 1 && value <= MAX_DELIVERY_DAYS;
  if (valid(min) && valid(max) && min <= max) return { min, max };
  if (valid(max) && min == null) return { min: max, max };
  return { ...DEFAULT_DELIVERY_DAYS };
}

/** A parcel with several items arrives when its slowest item is ready. */
export function slowestDeliveryDays(products: EstimateFields[]): DeliveryDays {
  return products.map(deliveryDays).reduce(
    (slowest, days) => ({ min: Math.max(slowest.min, days.min), max: Math.max(slowest.max, days.max) }),
    { min: 0, max: 0 },
  );
}

/** Today's calendar date in Kosovo, as a UTC midnight. */
function today(now: Date): Date {
  // formatToParts, not format: the parts don't depend on the locale's layout.
  const parts = new Intl.DateTimeFormat("en-US", { timeZone: TIME_ZONE, year: "numeric", month: "numeric", day: "numeric" }).formatToParts(now);
  const part = (type: string) => Number(parts.find((entry) => entry.type === type)?.value);
  return new Date(Date.UTC(part("year"), part("month") - 1, part("day")));
}

/**
 * Kosovo's public holidays with a fixed date (month-day): New Year, Orthodox
 * Christmas, Independence Day, Constitution Day, Labour Day, Europe Day and
 * Catholic Christmas. Easter and Bajram move every year and are not included.
 */
const FIXED_HOLIDAYS = new Set(["01-01", "01-02", "01-07", "02-17", "04-09", "05-01", "05-09", "12-25"]);

function isBusinessDay(date: Date): boolean {
  const weekday = date.getUTCDay();
  return weekday !== 0 && weekday !== 6 && !FIXED_HOLIDAYS.has(date.toISOString().slice(5, 10));
}

/** The date `days` business days (weekdays that are not holidays) after `from`. */
export function addBusinessDays(from: Date, days: number): Date {
  const date = new Date(from);
  let left = days;
  while (left > 0) {
    date.setUTCDate(date.getUTCDate() + 1);
    if (isBusinessDay(date)) left -= 1;
  }
  return date;
}

// Spelled out rather than taken from Intl: browsers without Albanian locale
// data fall back to another language ("Montag 7 Dezember").
const WEEKDAYS = ["e diel", "e hënë", "e martë", "e mërkurë", "e enjte", "e premte", "e shtunë"];
const MONTHS = ["janar", "shkurt", "mars", "prill", "maj", "qershor", "korrik", "gusht", "shtator", "tetor", "nëntor", "dhjetor"];
const month = { format: (date: Date) => MONTHS[date.getUTCMonth()] };
const describe = (date: Date) => `${WEEKDAYS[date.getUTCDay()]} ${date.getUTCDate()}`;

/**
 * "e martë 8 – e enjte 10 dhjetor" for an order placed now. Weekends and
 * fixed holidays are skipped; the range stays a guide, not a promise.
 */
export function arrivalWindow(days: DeliveryDays, now = new Date()): string {
  const start = today(now);
  const first = addBusinessDays(start, days.min);
  const last = addBusinessDays(start, days.max);
  if (first.getTime() === last.getTime()) return `${describe(first)} ${month.format(first)}`;
  const sameMonth = first.getUTCMonth() === last.getUTCMonth();
  return `${describe(first)}${sameMonth ? "" : ` ${month.format(first)}`} – ${describe(last)} ${month.format(last)}`;
}

/** "2–4 ditë pune", shown until the dates are worked out in the browser. */
export function businessDaysLabel(days: DeliveryDays): string {
  return days.min === days.max ? `${days.max} ditë pune` : `${days.min}–${days.max} ditë pune`;
}
