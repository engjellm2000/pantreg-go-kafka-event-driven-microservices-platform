import data from "./business.json" with { type: "json" };

/** The company behind Pantreg, as the legal pages, footer and emails print it. */
export type Business = {
  placeholder: boolean;
  legalName: string;
  businessNumber: string;
  address: string;
  supportEmail: string;
  supportPhone: string;
  supportHours: string;
  sellerTerms: { version: string; commissionPercent: number; payoutHoldDays: number };
};

export const business: Business = data;

/** True until the owner fills in the real company details; a release tag fails while it is. */
export const isPlaceholder: boolean = data.placeholder === true;

/** The seller terms in force: the version a shop accepts, the commission and the payout hold. */
export const sellerTerms = business.sellerTerms;
