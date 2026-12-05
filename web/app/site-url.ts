/** The storefront's public origin (APP_PUBLIC_URL), for absolute links in the sitemap and product data. */
export function publicBaseUrl() {
  const configured = process.env.APP_PUBLIC_URL?.trim();
  if (!configured) return "http://localhost:3000";

  try {
    const url = new URL(configured);
    if (url.protocol !== "http:" && url.protocol !== "https:") return "http://localhost:3000";
    return url.toString().replace(/\/$/, "");
  } catch {
    return "http://localhost:3000";
  }
}

