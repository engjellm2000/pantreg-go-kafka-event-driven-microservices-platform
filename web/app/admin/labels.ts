/** Staff-facing names for the codes the services use. Unknown codes show as they are. */

function labeller(labels: Record<string, string>) {
  return (code: string) => (Object.hasOwn(labels, code) ? labels[code] : code);
}

export const orderStatusLabel = labeller({
  PENDING_INVENTORY: "Po rezervohet stoku",
  PENDING_FRAUD_REVIEW: "Në shqyrtim",
  PENDING_PAYMENT: "Pret pagesën",
  PENDING_FINANCE_APPROVAL: "Pret aprovimin e kësteve",
  CONFIRMED: "E konfirmuar (paguhet në dorëzim)",
  PAID: "E paguar",
  REFUND_REQUESTED: "Rimbursim i kërkuar",
  REFUNDED: "E rimbursuar",
  CANCELLED: "E anuluar",
  FAILED: "Nuk u përfundua",
});

export const shipmentStatusLabel = labeller({
  AWAITING_PAYMENT: "Pret pagesën",
  READY: "Gati për nisje",
  DISPATCHED: "U nis",
  IN_TRANSIT: "Në rrugë",
  DELIVERED: "U dorëzua",
  CANCELLED: "U anulua",
});

export const returnStatusLabel = labeller({
  REQUESTED: "Pret shqyrtimin",
  APPROVED: "E aprovuar",
  REJECTED: "E refuzuar",
  RECEIVED: "Malli u pranua",
});

export const payoutStatusLabel = labeller({
  CREATED: "Për t'u paguar",
  PAID: "E paguar",
  FAILED: "Dështoi",
  CANCELLED: "E anuluar",
});

const installmentBanks: Record<string, string> = {
  NLB: "NLB",
  PROCREDIT: "ProCredit",
  RAIFFEISEN: "Raiffeisen",
  TEB: "TEB",
};

const paymentMethods = labeller({ COD: "Para në dorë", RAIFFEISEN: "Kartë (Raiffeisen)" });

export function paymentMethodLabel(method: string) {
  const bank = method.startsWith("INSTALLMENT_") ? method.slice("INSTALLMENT_".length) : "";
  return bank && Object.hasOwn(installmentBanks, bank) ? `Këste me ${installmentBanks[bank]}` : paymentMethods(method);
}

export const fraudReasonLabel = labeller({
  CUSTOMER_ORDER_VELOCITY: "Shumë porosi nga i njëjti klient në pak kohë",
  UNUSUAL_ITEM_QUANTITY: "Sasi e pazakontë artikujsh",
  MANUAL_APPROVED: "Lejuar nga stafi",
  MANUAL_DECLINED: "Refuzuar nga stafi",
});

const actions: Record<string, string> = {
  "seller.approve": "Aprovoi shitësin",
  "seller.suspend": "Pezulloi shitësin",
  "seller.reinstate": "Riktheu shitësin",
  "listing.approve": "Aprovoi produktin",
  "listing.reject": "Refuzoi produktin",
  "listing.suspend": "Pezulloi produktin",
  "homepage.publish": "Publikoi faqen kryesore",
  "review.moderate": "Moderoi vlerësimin",
  "fraud.allow": "Lejoi porosinë",
  "fraud.deny": "Refuzoi porosinë",
  "refund.card": "Nisi rimbursim në kartë",
  "refund.manual": "Regjistroi rimbursim me transfertë",
  "return.approve": "Aprovoi kthimin",
  "return.reject": "Refuzoi kthimin",
  "return.receive": "Pranoi mallin e kthyer",
  "shipment.move": "Ndryshoi gjendjen e dërgesës",
  "payout.create": "Krijoi pagesë për shitësin",
  "payout.paid": "Shënoi pagesën të paguar",
  "payout.cancel": "Anuloi pagesën",
  "coupon.create": "Krijoi kupon",
  "coupon.deactivate": "Çaktivizoi kuponin",
  "role.grant": "Dha rol",
  "role.revoke": "Hoqi rol",
};

/** Every action the activity log records, for its filter. */
export const auditActions = Object.keys(actions);

export const actionLabel = labeller(actions);

/** The short order number staff and customers use: "#AB12CD34". */
export function orderNumber(id: string) {
  return `#${id.slice(0, 8).toUpperCase()}`;
}

export const fraudDecisionLabel = (decision: string) =>
  decision === "" ? "Pa vlerësim" : labeller({ ALLOW: "Lejuar", REVIEW: "Pret shqyrtimin", DENY: "Refuzuar", CLOSED: "Mbyllur" })(decision);

export type Tone = "neutral" | "success" | "warning" | "danger" | "brand";

const tones: Record<string, Tone> = {
  PAID: "success", CONFIRMED: "success", DELIVERED: "success", APPROVED: "success", RECEIVED: "success", ALLOW: "success",
  PENDING_INVENTORY: "warning", PENDING_FRAUD_REVIEW: "warning", PENDING_PAYMENT: "warning", PENDING_FINANCE_APPROVAL: "warning",
  REFUND_REQUESTED: "warning", REQUESTED: "warning", READY: "warning", CREATED: "warning", REVIEW: "warning",
  AWAITING_PAYMENT: "neutral", DISPATCHED: "brand", IN_TRANSIT: "brand", REFUNDED: "neutral",
  FAILED: "danger", CANCELLED: "danger", REJECTED: "danger", DENY: "danger",
  PENDING: "warning", SUSPENDED: "danger",
};

/** The badge colour for any order, shipment, return, payout or fraud status. */
export function statusTone(status: string): Tone {
  return Object.hasOwn(tones, status) ? tones[status] : "neutral";
}

const when = new Intl.DateTimeFormat("sq-AL", { dateStyle: "medium", timeStyle: "short", timeZone: "Europe/Belgrade" });
const day = new Intl.DateTimeFormat("sq-AL", { dateStyle: "medium", timeZone: "Europe/Belgrade" });

/** A date and time in Kosovo's time zone, the same on the server and in the browser. */
export function formatWhen(iso: string) {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? "" : when.format(date);
}

export function formatDay(iso: string) {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? "" : day.format(date);
}

// The moves fulfilment accepts (validFulfilmentTransition in the fulfilment service).
const shipmentMoves: Record<string, string[]> = {
  READY: ["DISPATCHED"],
  DISPATCHED: ["IN_TRANSIT", "DELIVERED"],
  IN_TRANSIT: ["DELIVERED"],
};

/** Where a shipment in this status may move next; none for final or waiting states. */
export function nextShipmentStatuses(status: string): string[] {
  return Object.hasOwn(shipmentMoves, status) ? [...shipmentMoves[status]] : [];
}

export const targetTypeLabel = labeller({
  order: "Porosia",
  seller: "Dyqani",
  payout: "Pagesa",
  return: "Kthimi",
  product: "Produkti",
  shipment: "Dërgesa",
  user: "Përdoruesi",
  coupon: "Kuponi",
  review: "Vlerësimi",
  homepage: "Faqja kryesore",
});

const targetScreens: Record<string, (id: string) => string> = {
  order: (id) => `/admin/orders/${encodeURIComponent(id)}`,
  seller: () => "/admin/sellers",
  payout: () => "/admin/payouts",
  return: () => "/admin/returns",
};

/** Where an activity log entry's target can be seen, or null when no screen shows it. */
export function activityTargetHref(targetType: string, targetId: string): string | null {
  return Object.hasOwn(targetScreens, targetType) ? targetScreens[targetType](targetId) : null;
}

export const sellerStatusLabel = labeller({
  PENDING: "Në pritje",
  APPROVED: "I miratuar",
  SUSPENDED: "I pezulluar",
});

/**
 * How long something has waited, for "pret prej …" ("waiting for …"): in our
 * own Albanian words, since browsers without Albanian data answer
 * Intl.RelativeTimeFormat("sq") in their own language.
 */
export function waitingFor(iso: string, now: number): string {
  const since = new Date(iso).getTime();
  if (Number.isNaN(since)) return "";
  const minutes = Math.floor(Math.max(0, now - since) / 60_000);
  if (minutes < 1) return "pak çastesh";
  if (minutes < 60) return minutes === 1 ? "1 minute" : `${minutes} minutash`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return hours === 1 ? "1 ore" : `${hours} orësh`;
  const days = Math.floor(hours / 24);
  return days === 1 ? "1 dite" : `${days} ditësh`;
}
