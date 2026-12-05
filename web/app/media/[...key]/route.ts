/**
 * Photos stored in our own storage, served under the shop's address: product
 * photos sellers uploaded (catalog service) and buyers' review photos
 * (reviews service). Names never change, so browsers and the image optimizer
 * keep them for a year.
 */
const productKeyPattern = /^products\/[A-Za-z0-9_-]{1,64}\/[A-Za-z0-9_-]{8,64}\.webp$/;
const reviewKeyPattern = /^reviews\/([A-Za-z0-9_-]{8,64}\.webp)$/;

export async function GET(_request: Request, context: { params: Promise<{ key: string[] }> }) {
  const key = (await context.params).key.join("/");
  const review = reviewKeyPattern.exec(key);
  const path = review ? `/v1/reviews/media/${review[1]}` : productKeyPattern.test(key) ? `/v1/media/${key}` : null;
  if (!path) return new Response("Not found", { status: 404 });
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const response = await fetch(`${gateway}${path}`, { cache: "no-store", signal: AbortSignal.timeout(10_000) });
    if (!response.ok) return new Response("Not found", { status: response.status === 404 ? 404 : 502 });
    return new Response(response.body, {
      headers: {
        "content-type": "image/webp",
        "cache-control": "public, max-age=31536000, immutable",
        "x-content-type-options": "nosniff",
      },
    });
  } catch {
    return new Response("Unavailable", { status: 503 });
  }
}
