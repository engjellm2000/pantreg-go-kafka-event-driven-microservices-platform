import { applyCorrelationHeaders } from "../../correlation";
import { MAX_UPLOAD_BYTES, processPhoto } from "./process-photo";

export const runtime = "nodejs";

/**
 * A seller uploads one product photo (multipart field "photo"). It is checked
 * and converted here (see processPhoto), then stored by the catalog service,
 * which answers with the photo's /media/... address.
 */
export async function POST(request: Request) {
  const declared = Number(request.headers.get("content-length") ?? 0);
  if (declared > MAX_UPLOAD_BYTES + 64 * 1024) {
    return Response.json({ error: "Fotografia mund të jetë deri në 10 MB." }, { status: 413 });
  }
  let file: FormDataEntryValue | null;
  try {
    file = (await request.formData()).get("photo");
  } catch {
    return Response.json({ error: "Zgjidh një fotografi." }, { status: 400 });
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
    const response = await fetch(`${gateway}/v1/seller/media`, {
      method: "POST", headers, body: new Uint8Array(photo.webp), cache: "no-store", signal: AbortSignal.timeout(20_000),
    });
    const body = await response.json().catch(() => ({})) as { url?: string; error?: string };
    if (!response.ok) {
      const error = response.status === 403 ? "Vetëm shitësit mund të ngarkojnë fotografi."
        : response.status === 409 ? "Dyqani ka arritur kufirin e fotografive."
        : "Fotografia nuk u ruajt. Provo përsëri.";
      return Response.json({ error, detail: body.error }, { status: response.status });
    }
    return Response.json({ url: body.url, width: photo.width, height: photo.height }, { status: 201 });
  } catch {
    return Response.json({ error: "Ruajtja e fotografive nuk është e disponueshme tani." }, { status: 503 });
  }
}
