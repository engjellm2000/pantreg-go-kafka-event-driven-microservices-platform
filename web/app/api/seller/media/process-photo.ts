import sharp, { type Metadata } from "sharp";

/** What a seller may upload, before processing. */
export const MAX_UPLOAD_BYTES = 10 * 1024 * 1024;
export const ACCEPTED_FORMATS = new Set(["jpeg", "png", "webp"]);
const MIN_SIDE = 300;
const MAX_SIDE = 2000;
// What the catalog accepts after processing.
const MAX_OUTPUT_BYTES = 3 * 1024 * 1024;

export type PhotoResult = { ok: true; webp: Buffer; width: number; height: number } | { ok: false; status: number; error: string };

/**
 * A seller's photo, made safe and light: checked to really be a JPEG, PNG or
 * WebP (by its content, not its name), turned upright from the camera's
 * orientation tag, shrunk to fit 2000x2000, and saved as WebP. sharp drops all
 * metadata unless asked to keep it, so the EXIF block (a phone photo's GPS
 * position, camera serial, time) never reaches the shop.
 */
export async function processPhoto(input: Buffer): Promise<PhotoResult> {
  let metadata: Metadata;
  try {
    // limitInputPixels refuses decompression bombs (a tiny file that expands
    // into an enormous image).
    metadata = await sharp(input, { limitInputPixels: 50_000_000 }).metadata();
  } catch {
    return { ok: false, status: 415, error: "Skedari nuk është fotografi e vlefshme." };
  }
  if (!metadata.format || !ACCEPTED_FORMATS.has(metadata.format)) {
    return { ok: false, status: 415, error: "Përdor fotografi JPEG, PNG ose WebP." };
  }
  // The orientation tag swaps width and height for 5-8.
  const rotated = (metadata.orientation ?? 1) >= 5;
  const width = (rotated ? metadata.height : metadata.width) ?? 0;
  const height = (rotated ? metadata.width : metadata.height) ?? 0;
  if (Math.min(width, height) < MIN_SIDE) {
    return { ok: false, status: 422, error: `Fotografia duhet të jetë të paktën ${MIN_SIDE}×${MIN_SIDE} piksel.` };
  }
  for (const quality of [82, 72, 60]) {
    const { data, info } = await sharp(input, { limitInputPixels: 50_000_000 })
      .rotate()
      .resize(MAX_SIDE, MAX_SIDE, { fit: "inside", withoutEnlargement: true })
      .webp({ quality })
      .toBuffer({ resolveWithObject: true });
    if (data.length <= MAX_OUTPUT_BYTES) return { ok: true, webp: data, width: info.width, height: info.height };
  }
  return { ok: false, status: 413, error: "Fotografia është shumë e madhe edhe pas kompresimit." };
}
