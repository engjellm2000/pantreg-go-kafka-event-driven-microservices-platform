export function formatPrice(amountMinor: number, currency: string) {
  if (!Number.isSafeInteger(amountMinor) || amountMinor < 0) return "Çmim i padisponueshëm";

  const formatted = new Intl.NumberFormat("en-US", {
    style: "decimal",
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(amountMinor / 100);
  const parts = formatted.split(".");
  const integer = parts[0].replace(/,/g, ".");
  const decimal = parts[1] ?? "00";
  const localized = `${integer},${decimal}`;

  if (currency === "EUR") return `${localized}€`;
  if (currency === "ALL") return `${localized} L`;
  return `${localized} ${currency}`;
}
