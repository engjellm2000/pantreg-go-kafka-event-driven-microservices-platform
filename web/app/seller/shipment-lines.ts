/** Each product in the seller's shipments once, in the order first seen. */
export function uniqueProductIds(shipments: { lines: { productId: string }[] }[]): string[] {
  return [...new Set(shipments.flatMap((shipment) => shipment.lines.map((line) => line.productId)))];
}

/** What to call a product on a packing line: its name, or its ID until the name is known. */
export function productLabel(productId: string, names: Record<string, string>): string {
  return names[productId] || productId;
}
