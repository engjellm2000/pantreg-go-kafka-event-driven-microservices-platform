const maxProductImages = 12;
const maxPhotoDescription = 150;
const uploadedPhotoPattern = /^\/media\/products\/[A-Za-z0-9_-]{1,64}\/[A-Za-z0-9_-]{8,64}\.webp$/;

/** A photo a seller uploaded (served from our own /media address) or a public HTTPS address. */
function isSafeProductImageUrl(imageUrl: unknown): imageUrl is string {
  if (typeof imageUrl !== "string" || imageUrl.length > 2048) return false;
  if (uploadedPhotoPattern.test(imageUrl)) return true;
  try {
    const url = new URL(imageUrl);
    return url.protocol === "https:" && url.hostname !== "" && url.username === "" && url.password === "";
  } catch {
    return false;
  }
}

export type ProductPhoto = { url: string; alt: string };

/**
 * A product's usable photos with the seller's description of each (alt
 * text; "" when not described), at most 12, duplicates and unsafe addresses
 * dropped. Descriptions stay with their photos when one is dropped.
 */
export function safeProductPhotos(imageUrls: unknown, imageAlts?: unknown): ProductPhoto[] {
  if (!Array.isArray(imageUrls)) return [];
  const alts = Array.isArray(imageAlts) ? imageAlts : [];
  const photos: ProductPhoto[] = [];
  const seen = new Set<string>();
  imageUrls.forEach((url, index) => {
    if (photos.length === maxProductImages || !isSafeProductImageUrl(url) || seen.has(url)) return;
    seen.add(url);
    const alt = alts[index];
    photos.push({ url, alt: typeof alt === "string" ? alt.trim().slice(0, maxPhotoDescription) : "" });
  });
  return photos;
}

export function safeProductImageUrls(value: unknown): string[] {
  return safeProductPhotos(value).map((photo) => photo.url);
}
