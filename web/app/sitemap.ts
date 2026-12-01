import type { MetadataRoute } from "next";
import { categoryHref, flattenCategoryTree } from "./category-tree";
import { getMerchantDirectory } from "./merchant-directory";

type CatalogEntry = {
  id?: unknown;
  published?: unknown;
  listingStatus?: unknown;
};

const catalogUrl = process.env.CATALOG_URL ?? "http://localhost:8080/v1/products";
const pageSize = 24;
const maxPages = 50;

function publicBaseUrl() {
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

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const baseUrl = publicBaseUrl();
  const entries: MetadataRoute.Sitemap = [
    {
      url: baseUrl,
      changeFrequency: "daily",
      priority: 1,
    },
    {
      url: `${baseUrl}/merchants`,
      changeFrequency: "weekly",
      priority: 0.6,
    },
    {
      url: `${baseUrl}/seller`,
      changeFrequency: "monthly",
      priority: 0.5,
    },
  ];

  for (const { path, depth } of flattenCategoryTree()) {
    entries.push({
      url: `${baseUrl}${categoryHref(path)}`,
      changeFrequency: "daily",
      priority: depth === 0 ? 0.8 : 0.6,
    });
  }

  for (let page = 0; page < maxPages; page += 1) {
    try {
      const response = await fetch(
        `${catalogUrl}?limit=${pageSize}&offset=${page * pageSize}`,
        { cache: "no-store" },
      );
      if (!response.ok) break;

      const payload: unknown = await response.json();
      if (!Array.isArray(payload)) break;

      for (const item of payload as CatalogEntry[]) {
        if (
          typeof item.id === "string"
          && item.id
          && (item.published !== false)
          && (item.listingStatus === undefined || item.listingStatus === "PUBLISHED")
        ) {
          entries.push({
            url: `${baseUrl}/products/${encodeURIComponent(item.id)}`,
            changeFrequency: "weekly",
            priority: 0.7,
          });
        }
      }

      if (response.headers.get("X-Has-More") !== "true") break;
    } catch {
      break;
    }
  }

  const { merchants } = await getMerchantDirectory();
  for (const merchant of merchants) {
    entries.push({
      url: `${baseUrl}/merchants/${encodeURIComponent(merchant.id)}`,
      changeFrequency: "weekly",
      priority: 0.6,
    });
  }

  return entries;
}
