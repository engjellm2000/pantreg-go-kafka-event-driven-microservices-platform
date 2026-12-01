export const FREE_DELIVERY_THRESHOLD_MINOR = 500_000;
export const STANDARD_DELIVERY_FEE_MINOR = 300;

export function getDeliveryAmounts(subtotalMinor: number) {
  const qualifiesForFreeDelivery = subtotalMinor >= FREE_DELIVERY_THRESHOLD_MINOR;

  return {
    feeMinor: qualifiesForFreeDelivery ? 0 : STANDARD_DELIVERY_FEE_MINOR,
    remainingForFreeDeliveryMinor: Math.max(0, FREE_DELIVERY_THRESHOLD_MINOR - subtotalMinor),
  };
}
