// Tracking and document link tokens are "<base64url>.<base64url>"; anything
// else is not worth a request.
const tokenPattern = /^[A-Za-z0-9_-]{1,400}\.[A-Za-z0-9_-]{1,100}$/;

/** The link token from the request's `t` parameter, or "" if malformed. */
export function linkToken(request: Request) {
  const token = new URL(request.url).searchParams.get("t") ?? "";
  return tokenPattern.test(token) ? token : "";
}
