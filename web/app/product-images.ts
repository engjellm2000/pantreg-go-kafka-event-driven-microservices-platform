const maxProductImages = 12;

export function safeProductImageUrls(value: unknown): string[] {
  if (!Array.isArray(value)) return [];

  const imageUrls = new Set<string>();
  for (const imageUrl of value) {
    if (typeof imageUrl !== "string" || imageUrl.length > 2048) continue;

    try {
      const url = new URL(imageUrl);
      if (url.protocol === "https:" && url.hostname !== "" && url.username === "" && url.password === "") {
        imageUrls.add(imageUrl);
      }
    } catch {
      continue;
    }

    if (imageUrls.size === maxProductImages) break;
  }
  return [...imageUrls];
}
