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
};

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
    REJECTED: "Kërkesa nuk u miratua. Për pyetje, na shkruaj te support@shopclass.al.",
    RECEIVED: "E morëm produktin e kthyer. Rimbursimi trajtohet veçmas nga ekipi ynë.",
  } as Record<string, string>)[status] ?? "";
}

/** Fulfilment's error when the 14-day return window has passed. */
export const returnWindowClosedError = "the return window has closed";

const deadlineFormat = new Intl.DateTimeFormat("sq-AL", { dateStyle: "medium", timeStyle: "short" });

/**
 * The return deadline (fulfilment's `returnBy`: 14 days after the order's
 * last delivery) as an Albanian sentence, and whether it is still open.
 * Null when there is no deadline yet.
 */
export function returnDeadline(returnBy: string | undefined, now = Date.now()) {
  const deadline = returnBy ? Date.parse(returnBy) : Number.NaN;
  if (Number.isNaN(deadline)) return null;
  const when = deadlineFormat.format(new Date(deadline));
  return now < deadline
    ? { open: true, text: `Mund të kërkosh kthim deri më ${when}.` }
    : { open: false, text: `Afati 14-ditor për kthim mbaroi më ${when}.` };
}

/** The message for a refused return request. */
export function returnRefusalMessage(status: number, error?: string) {
  if (status === 409 && error === returnWindowClosedError) return "Afati 14-ditor për kthim ka kaluar.";
  if (status === 409) return "Kjo porosi tashmë ka një kërkesë aktive ose nuk kualifikohet për kthim.";
  return "";
}
