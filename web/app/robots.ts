import type { MetadataRoute } from "next";

export const dynamic = "force-dynamic";

export default function robots(): MetadataRoute.Robots {
  const publicUrl = process.env.APP_PUBLIC_URL?.trim();

  return {
    rules: {
      userAgent: "*",
      allow: "/",
      disallow: [
        "/account",
        "/admin",
        "/api/",
        "/cart",
        "/checkout",
        "/login",
        "/orders",
        "/search",
        "/seller",
        "/verify",
      ],
    },
    ...(publicUrl
      ? { sitemap: `${publicUrl.replace(/\/$/, "")}/sitemap.xml` }
      : {}),
  };
}
