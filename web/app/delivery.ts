// Must match Pricing's PRICING_FREE_SHIPPING_THRESHOLD_MINOR, which charges the
// real fee. 0 turns free delivery off: every shop's delivery costs the fee and
// no "add X for free delivery" hints are shown.
export const FREE_DELIVERY_THRESHOLD_MINOR = 0;
export const STANDARD_DELIVERY_FEE_MINOR = 300;

export function getDeliveryAmounts(subtotalMinor: number) {
  const freeDeliveryOn = FREE_DELIVERY_THRESHOLD_MINOR > 0;
  const qualifiesForFreeDelivery = freeDeliveryOn && subtotalMinor >= FREE_DELIVERY_THRESHOLD_MINOR;

  return {
    feeMinor: qualifiesForFreeDelivery ? 0 : STANDARD_DELIVERY_FEE_MINOR,
    remainingForFreeDeliveryMinor: freeDeliveryOn ? Math.max(0, FREE_DELIVERY_THRESHOLD_MINOR - subtotalMinor) : 0,
  };
}
