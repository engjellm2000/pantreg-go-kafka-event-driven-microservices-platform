import { applyCorrelationHeaders } from "../../correlation";
import { MAX_UPLOAD_BYTES, processPhoto } from "../../seller/media/process-photo";

export const runtime = "nodejs";

/**
 * A buyer adds one photo to the review they are writing (multipart fields
 * "photo" and "productId"). Like a seller's photo, it is checked, turned
 * upright, stripped of its metadata and converted to WebP here (see
 * processPhoto); the reviews service stores it if the buyer received the
 * product and answers with its /media/reviews/... address.
 */
export async function POST(request: Request) {
  const declared = Number(request.headers.get("content-length") ?? 0);
  if (declared > MAX_UPLOAD_BYTES + 64 * 1024) {
    return Response.json({ error: "Fotografia mund të jetë deri në 10 MB." }, { status: 413 });
  }
  let form: FormData;
  try {
    form = await request.formData();
  } catch {
    return Response.json({ error: "Zgjidh një fotografi." }, { status: 400 });
  }
  const file = form.get("photo");
  const productId = String(form.get("productId") ?? "").trim();
  if (!productId || productId.length > 160) {
    return Response.json({ error: "Produkti mungon." }, { status: 400 });
  }
  if (!(file instanceof File) || file.size === 0) {
    return Response.json({ error: "Zgjidh një fotografi." }, { status: 400 });
  }
  if (file.size > MAX_UPLOAD_BYTES) {
    return Response.json({ error: "Fotografia mund të jetë deri në 10 MB." }, { status: 413 });
  }
  const photo = await processPhoto(Buffer.from(await file.arrayBuffer()));
  if (!photo.ok) return Response.json({ error: photo.error }, { status: photo.status });

  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const headers = new Headers({ cookie: request.headers.get("cookie") ?? "", "content-type": "image/webp" });
  applyCorrelationHeaders(request, headers);
  try {
    const response = await fetch(`${gateway}/v1/reviews/media?productId=${encodeURIComponent(productId)}`, {
      method: "POST", headers, body: new Uint8Array(photo.webp), cache: "no-store", signal: AbortSignal.timeout(20_000),
    });
    const body = await response.json().catch(() => ({})) as { url?: string; error?: string };
    if (!response.ok) {
      const error = response.status === 401 ? "Hyr në llogari për të shtuar fotografi."
        : response.status === 403 ? "Mund të shtosh fotografi vetëm për produkte që ke marrë."
        : response.status === 429 ? "Ke shtuar shumë fotografi sot. Provo nesër."
        : "Fotografia nuk u ruajt. Provo përsëri.";
      return Response.json({ error, detail: body.error }, { status: response.status });
    }
    return Response.json({ url: body.url }, { status: 201 });
  } catch {
    return Response.json({ error: "Ruajtja e fotografive nuk është e disponueshme tani." }, { status: 503 });
  }
}
