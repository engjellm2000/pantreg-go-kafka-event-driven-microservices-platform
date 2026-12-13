// With the extension, so node --test can load this file and its tests.
import { business } from "./business.ts";
import { isValidIban, normalizeIban } from "./iban.ts";

/** A customer's return request, as fulfilment returns it. */
export type ReturnRequest = {
  id: string;
  orderId: string;
  reason: string;
  details?: string;
  status: "REQUESTED" | "APPROVED" | "REJECTED" | "RECEIVED";
  decisionNote?: string;
  createdAt: string;
  updatedAt?: string;
  /** The last four digits of the account a cash order is refunded to. */
  refundIbanLast4?: string;
};

/** Why a cash order's return asks for a bank account. */
export const cashRefundNote = "Porosia u pagua me para në dorë, prandaj rimbursimin e bëjmë me transfertë bankare.";

/** What is wrong with the refund account typed into a return form, or "" when it can be sent. */
export function refundAccountProblem(iban: string, holder: string): string {
  if (!isValidIban(normalizeIban(iban))) {
    return "Kontrollo IBAN-in: fillon me kodin e shtetit (p.sh. XK05) dhe ka të gjitha shifrat e llogarisë.";
  }
  const name = holder.trim();
  if (name.length < 2 || name.length > 140) return "Shkruaj emrin e mbajtësit të llogarisë, siç e ka banka.";
  return "";
}

/** The refund account of a submitted return, without revealing it. */
export function refundAccountSummary(last4: string): string {
  return `IBAN •••• ${last4}`;
}

export const returnReasons: [code: string, label: string][] = [
  ["DAMAGED", "Artikulli është dëmtuar"],
  ["WRONG_ITEM", "Mora artikullin e gabuar"],
  ["NOT_AS_DESCRIBED", "Artikulli nuk përputhet me përshkrimin"],
  ["CHANGED_MIND", "Ndryshova mendje"],
  ["OTHER", "Arsye tjetër"],
];

export function returnReasonLabel(reason: string) {
  return returnReasons.find(([code]) => code === reason)?.[1] ?? reason;
}

export function returnStatusLabel(status: string) {
  return ({
    REQUESTED: "Në shqyrtim",
    APPROVED: "Kthimi u miratua",
    REJECTED: "Kërkesa u refuzua",
    RECEIVED: "Produkti u pranua",
  } as Record<string, string>)[status] ?? status;
}

/** What happens next, for a request that already exists. */
export function returnStatusHint(status: string) {
  return ({
    REQUESTED: "Ekipi ynë po e shqyrton kërkesën. Do të të njoftojmë me email kur të merret vendimi.",
    APPROVED: "Kthimi u miratua. Ekipi ynë do të të kontaktojë për dërgimin e produktit.",
    REJECTED: `Kërkesa nuk u miratua. Për pyetje, na shkruaj te ${business.supportEmail}.`,
    RECEIVED: "E morëm produktin e kthyer. Rimbursimi trajtohet veçmas nga ekipi ynë.",
  } as Record<string, string>)[status] ?? "";
}

/** Days after the order's last delivery during which a return can be requested (fulfilment's returnWindow). */
export const returnWindowDays = 14;

/** Fulfilment's error when the return window has passed. */
export const returnWindowClosedError = "the return window has closed";

const deadlineFormat = new Intl.DateTimeFormat("sq-AL", { dateStyle: "medium", timeStyle: "short" });

/**
 * The return deadline (fulfilment's `returnBy`: returnWindowDays after the order's
 * last delivery) as an Albanian sentence, and whether it is still open.
 * Null when there is no deadline yet.
 */
export function returnDeadline(returnBy: string | undefined, now = Date.now()) {
  const deadline = returnBy ? Date.parse(returnBy) : Number.NaN;
  if (Number.isNaN(deadline)) return null;
  const when = deadlineFormat.format(new Date(deadline));
  return now < deadline
    ? { open: true, text: `Mund të kërkosh kthim deri më ${when}.` }
    : { open: false, text: `Afati ${returnWindowDays}-ditor për kthim mbaroi më ${when}.` };
}

/** The message for a refused return request. */
export function returnRefusalMessage(status: number, error?: string) {
  if (status === 409 && error === returnWindowClosedError) return `Afati ${returnWindowDays}-ditor për kthim ka kaluar.`;
  if (status === 409) return "Kjo porosi tashmë ka një kërkesë aktive ose nuk kualifikohet për kthim.";
  return "";
}
