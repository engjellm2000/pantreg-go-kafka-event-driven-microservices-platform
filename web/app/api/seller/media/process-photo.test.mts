import assert from "node:assert/strict";
import test from "node:test";
import sharp from "sharp";
import { processPhoto } from "./process-photo.ts";

const photo = (width: number, height: number) =>
  sharp({ create: { width, height, channels: 3, background: { r: 200, g: 120, b: 40 } } });

test("a phone photo comes out upright, as WebP, without its metadata", async () => {
  // 1200x800 stored sideways (orientation 6), with a GPS position in its EXIF.
  const input = await photo(1200, 800).jpeg()
    .withMetadata({ orientation: 6 })
    .withExifMerge({ IFD0: { Make: "PhoneCo" }, IFD3: { GPSLatitudeRef: "N", GPSLatitude: "42/1 39/1 0/1" } })
    .toBuffer();
  assert.ok((await sharp(input).metadata()).exif, "the test photo carries EXIF");
  assert.equal((await sharp(input).metadata()).orientation, 6);
  const result = await processPhoto(input);
  assert.ok(result.ok);
  const out = await sharp(result.webp).metadata();
  assert.equal(out.format, "webp");
  assert.equal(out.width, 800);
  assert.equal(out.height, 1200);
  assert.equal(out.exif, undefined, "EXIF (with GPS) must be gone");
  assert.equal(out.orientation, undefined);
});

test("large photos are shrunk to fit 2000x2000", async () => {
  const result = await processPhoto(await photo(4000, 3000).png().toBuffer());
  assert.ok(result.ok);
  assert.equal(result.width, 2000);
  assert.equal(result.height, 1500);
});

test("too small, SVG and non-images are refused", async () => {
  const small = await processPhoto(await photo(200, 600).jpeg().toBuffer());
  assert.equal(small.ok ? 0 : small.status, 422);
  const svg = await processPhoto(Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" width="900" height="900"><script>alert(1)</script></svg>'));
  assert.equal(svg.ok ? 0 : svg.status, 415);
  const text = await processPhoto(Buffer.from("this is not an image at all"));
  assert.equal(text.ok ? 0 : text.status, 415);
});
