export const requestBodyLimit = 32 * 1024;

export type LimitedRequestText =
  | { ok: true; text: string }
  | { ok: false; status: 413; error: string };

export async function readLimitedRequestText(
  request: Request,
  maxBytes = requestBodyLimit,
): Promise<LimitedRequestText> {
  const declaredLength = request.headers.get("content-length");
  if (declaredLength) {
    const parsedLength = Number(declaredLength);
    if (Number.isFinite(parsedLength) && parsedLength > maxBytes) {
      return { ok: false, status: 413, error: "The request is too large." };
    }
  }

  const text = await request.text();
  if (new TextEncoder().encode(text).byteLength > maxBytes) {
    return { ok: false, status: 413, error: "The request is too large." };
  }
  return { ok: true, text };
}
