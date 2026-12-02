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
