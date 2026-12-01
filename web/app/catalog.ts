import type { StoreProduct } from "./cart-provider";
import { safeProductImageUrls } from "./product-images";

export const featuredProducts: StoreProduct[] = [
  {
    id: "lattafa-khamrah",
    name: "Khamrah",
    brandName: "Lattafa Perfumes",
    description: "Aromë orientale me erëza të ngrohta, fruta të ëmbla dhe bazë vaniljeje.",
    details: {
      "Viti i lançimit": "2022",
      Përdorimi: "Unisex",
      Hyrje: "Kanellë · arrëmyshk · bergamot",
      Zemër: "Hurma · praline · tuberozë · mahonial",
      Bazë: "Vanilje · tonka · amberwood · mirrë · benzoin · akigalawood",
    },
    sourceUrl: "https://www.fragrantica.com/perfume/Lattafa-Perfumes/Khamrah-75805.html",
    priceMinor: 3990,
    currency: "EUR",
    merchantName: "Lattafa",
    merchantType: "PARTNER",
    category: "Bukuri & kujdes > Parfume > Parfume orientale",
    imageUrls: ["https://fimgs.net/mdimg/perfume/375x500.75805.jpg"],
  },
  {
    id: "lattafa-yara",
    name: "Yara",
    brandName: "Lattafa Perfumes",
    description: "Aromë orientale me vanilje, nota tropikale dhe nuanca të buta pudrore.",
    details: {
      "Viti i lançimit": "2020",
      Përdorimi: "Për femra",
      Hyrje: "Orkide · heliotrop · mandarinë",
      Zemër: "Aromë gourmand · fruta tropikale",
      Bazë: "Vanilje · mysk · dru sandali",
    },
    sourceUrl: "https://www.fragrantica.com/perfume/Lattafa-Perfumes/Yara-76880.html",
    priceMinor: 3490,
    currency: "EUR",
    merchantName: "Lattafa",
    merchantType: "PARTNER",
    category: "Bukuri & kujdes > Parfume > Parfume orientale",
    imageUrls: ["https://fimgs.net/mdimg/perfume/375x500.76880.jpg"],
  },
  {
    id: "maison-baroque-rouge",
    name: "Baroque Rouge 540",
    brandName: "Maison Alhambra",
    description: "Aromë orientale me shafran, fruta agrume, lule të bardha dhe dru kashmiri.",
    details: {
      "Viti i lançimit": "2021",
      Përdorimi: "Unisex",
      Hyrje: "Shafran · dardhë · mandarinë",
      Zemër: "Jasemin · ylang-ylang · zambak",
      Bazë: "Amber · dru kashmiri · mysk",
    },
    sourceUrl: "https://www.fragrantica.com/perfume/Maison-Alhambra/Baroque-Rouge-540-89849.html",
    priceMinor: 4590,
    currency: "EUR",
    merchantName: "Maison Alhambra",
    merchantType: "PARTNER",
    category: "Bukuri & kujdes > Parfume > Parfume orientale",
    imageUrls: ["https://fimgs.net/mdimg/perfume/375x500.89849.jpg"],
  },
  {
    id: "apple-macbook-neo",
    name: "MacBook Neo",
    brandName: "Apple",
    description: "Laptop nga linja MacBook Neo. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.",
    details: {
      "Çmimi referencë": "Apple Ireland: €799; oferta lokale dhe konfigurimi duhen konfirmuar.",
    },
    sourceUrl: "https://www.apple.com/ie/macbook-neo/",
    priceMinor: 79900,
    currency: "EUR",
    merchantName: "ShopClass",
    merchantType: "OWN",
    category: "Teknologji > Kompjuterë > Laptopë",
    imageUrls: ["https://www.apple.com/v/macbook-neo/b/images/meta/macbook_neo__f2p1f7yafjyy_og.png?202608070402"],
  },
];

const catalogURL = process.env.CATALOG_URL ?? "http://localhost:8080/v1/products";
const analyticsURL = process.env.ANALYTICS_URL ?? "http://localhost:8080/v1/analytics";
const catalogPageSize = 100;
const catalogRequestTimeoutMs = 3_000;

function isStoreProduct(product: unknown): product is StoreProduct {
  if (!product || typeof product !== "object") return false;
  const value = product as Record<string, unknown>;
  const minDeliveryDays = value.estimatedDeliveryMinBusinessDays;
  const maxDeliveryDays = value.estimatedDeliveryMaxBusinessDays;
  const deliveryEstimateAbsent =
    (minDeliveryDays === undefined || minDeliveryDays === null) &&
    (maxDeliveryDays === undefined || maxDeliveryDays === null);
  const validDeliveryEstimate = deliveryEstimateAbsent ||
    (typeof minDeliveryDays === "number" && Number.isInteger(minDeliveryDays) &&
      typeof maxDeliveryDays === "number" && Number.isInteger(maxDeliveryDays) &&
      minDeliveryDays >= 1 && maxDeliveryDays <= 60 && minDeliveryDays <= maxDeliveryDays);
  return (
    typeof value.id === "string" &&
    (value.merchantId === undefined || typeof value.merchantId === "string") &&
    typeof value.name === "string" &&
    typeof value.priceMinor === "number" &&
    Number.isFinite(value.priceMinor) &&
    value.priceMinor >= 0 &&
    (value.compareAtPriceMinor === undefined ||
      value.compareAtPriceMinor === null ||
      (typeof value.compareAtPriceMinor === "number" &&
        Number.isFinite(value.compareAtPriceMinor) &&
        value.compareAtPriceMinor >= 0)) &&
    typeof value.currency === "string" &&
    typeof value.merchantName === "string" &&
    (value.merchantType === "OWN" || value.merchantType === "PARTNER") &&
    typeof value.category === "string" &&
    (value.brandName === undefined || typeof value.brandName === "string") &&
    (value.description === undefined || typeof value.description === "string") &&
    (value.sourceUrl === undefined || typeof value.sourceUrl === "string") &&
    validDeliveryEstimate &&
    (value.details === undefined ||
      (typeof value.details === "object" && value.details !== null &&
        !Array.isArray(value.details) &&
        Object.values(value.details).every((item) => typeof item === "string")))
  );
}

function normalizeProduct(product: StoreProduct): StoreProduct {
  return {
    ...product,
    merchantName: product.merchantName || "Partner",
    category: product.category || "Zgjedhje e veçantë",
    imageUrls: safeProductImageUrls(product.imageUrls),
  };
}

function previewResult(productId?: string) {
  return {
    products: featuredProducts,
    product: featuredProducts.find((product) => product.id === productId) ?? null,
    previewMode: true,
    hasMore: false,
  };
}

export async function getProducts(): Promise<{ products: StoreProduct[]; previewMode: boolean; hasMore: boolean }> {
  try {
    const response = await fetch(
      `${catalogURL}?limit=${catalogPageSize}&offset=0`,
      { next: { revalidate: 60 }, signal: AbortSignal.timeout(catalogRequestTimeoutMs) },
    );
    if (!response.ok) return { ...previewResult(), products: featuredProducts };

    const result: unknown = await response.json();
    if (!Array.isArray(result) || result.length === 0) {
      return { ...previewResult(), products: featuredProducts };
    }

    const products = result.filter(isStoreProduct).map(normalizeProduct);

    return products.length
      ? {
          products,
          previewMode: false,
          hasMore: response.headers.get("X-Has-More") === "true",
        }
      : { ...previewResult(), products: featuredProducts };
  } catch {
    return { ...previewResult(), products: featuredProducts };
  }
}

function normalizeText(value: string) {
  return value.normalize("NFKC").trim().toLocaleLowerCase("sq");
}

type PopularProductSignal = {
  productId: string;
  paidOrders: number;
  units?: number;
};

function isPopularProductSignal(value: unknown): value is PopularProductSignal {
  if (!value || typeof value !== "object") return false;
  const signal = value as Record<string, unknown>;
  return typeof signal.productId === "string" &&
    typeof signal.paidOrders === "number" &&
    Number.isInteger(signal.paidOrders) &&
    signal.paidOrders >= 5 &&
    (signal.units === undefined ||
      (typeof signal.units === "number" && Number.isInteger(signal.units) && signal.units >= 0));
}

export async function getPopularProducts(products: StoreProduct[], limit = 4): Promise<StoreProduct[]> {
  const merchantIds = [...new Set(
    products
      .filter((product) => product.merchantType === "PARTNER")
      .map((product) => product.merchantId)
      .filter((merchantId): merchantId is string => Boolean(merchantId)),
  )].slice(0, 100);
  if (merchantIds.length === 0) return [];

  try {
    const url = new URL(`${analyticsURL}/popular-products`);
    url.searchParams.set("merchantIds", merchantIds.join(","));
    url.searchParams.set("limit", "20");
    const response = await fetch(url, {
      next: { revalidate: 60 },
      signal: AbortSignal.timeout(catalogRequestTimeoutMs),
    });
    if (!response.ok) {
      console.warn("Could not load popular partner products", response.status);
      return [];
    }

    const result: unknown = await response.json();
    if (!Array.isArray(result)) {
      console.warn("Analytics returned an invalid popular product list");
      return [];
    }

    const productsById = new Map(
      products.filter((product) => product.merchantType === "PARTNER").map((product) => [product.id, product]),
    );
    const signals = result.filter(isPopularProductSignal);
    return signals
      .map((signal) => ({
        product: productsById.get(signal.productId),
        paidOrders: signal.paidOrders,
        units: signal.units ?? 0,
      }))
      .filter((entry): entry is { product: StoreProduct; paidOrders: number; units: number } =>
        entry.product !== undefined && entry.product.merchantId !== undefined &&
        merchantIds.includes(entry.product.merchantId),
      )
      .sort((left, right) => right.paidOrders - left.paidOrders || right.units - left.units)
      .slice(0, limit)
      .map((entry) => entry.product);
  } catch (error) {
    console.warn("Could not load popular partner products", error);
    return [];
  }
}

async function getPopularProductSignals(product: StoreProduct): Promise<PopularProductSignal[]> {
  if (!product.merchantId) return [];
  try {
    const url = `${analyticsURL}/popular-products?merchantId=${encodeURIComponent(product.merchantId)}&limit=4`;
    const response = await fetch(url, {
      next: { revalidate: 60 },
      signal: AbortSignal.timeout(catalogRequestTimeoutMs),
    });
    if (!response.ok) {
      console.warn("Could not load paid-order popularity signals", response.status);
      return [];
    }
    const result: unknown = await response.json();
    if (!Array.isArray(result)) {
      console.warn("Analytics returned an invalid popular product list");
      return [];
    }
    return result.filter(isPopularProductSignal);
  } catch (error) {
    console.warn("Could not load paid-order popularity signals", error);
    return [];
  }
}

export async function getRelatedProducts(
  product: StoreProduct,
  limit = 4,
): Promise<StoreProduct[]> {
  try {
    const [response, popularSignals] = await Promise.all([
      fetch(
        `${catalogURL}?relatedTo=${encodeURIComponent(product.id)}&limit=${limit}`,
        { next: { revalidate: 60 }, signal: AbortSignal.timeout(catalogRequestTimeoutMs) },
      ),
      getPopularProductSignals(product),
    ]);
    if (!response.ok) {
      console.warn("Could not load catalog for related product suggestions", response.status);
      return [];
    }

    const result: unknown = await response.json();
    if (!Array.isArray(result)) {
      console.warn("Catalog returned an invalid related product list");
      return [];
    }

    const relatedCandidates = result.filter(isStoreProduct).map(normalizeProduct);
    const relatedById = new Map(relatedCandidates.map((candidate) => [candidate.id, candidate]));
    const popularCandidates = await Promise.all(popularSignals.map(async (signal) => {
      if (signal.productId === product.id) return null;
      const relatedCandidate = relatedById.get(signal.productId);
      if (relatedCandidate?.merchantId === product.merchantId) return relatedCandidate;
      const detail = await getProduct(signal.productId);
      return !detail.previewMode && detail.product?.merchantId === product.merchantId
        ? detail.product
        : null;
    }));
    const candidatesById = new Map(relatedCandidates.map((candidate) => [candidate.id, candidate]));
    for (const candidate of popularCandidates) {
      if (candidate) candidatesById.set(candidate.id, candidate);
    }
    const popularityById = new Map(popularSignals.map((signal) => [signal.productId, signal.paidOrders]));
    const category = normalizeText(product.category);
    return [...candidatesById.values()]
      .filter((candidate) => candidate.id !== product.id && candidate.currency === product.currency)
      .map((candidate) => {
        const categoryMatch = normalizeText(candidate.category) === category;
        const sellerMatch = candidate.merchantId && product.merchantId
          ? candidate.merchantId === product.merchantId
          : normalizeText(candidate.merchantName) === normalizeText(product.merchantName);
        const merchantTypeMatch = candidate.merchantType === product.merchantType;
        const priceDifference = Math.abs(candidate.priceMinor - product.priceMinor) /
          Math.max(product.priceMinor, 1);
        const priceMatch = priceDifference <= 0.3;
        if (!categoryMatch && !sellerMatch) {
          return null;
        }
        const score = Number(categoryMatch) * 8 + Number(sellerMatch) * 2 +
          Number(merchantTypeMatch) + Number(priceMatch);
        return {
          candidate,
          score,
          priceDifference,
          paidOrders: popularityById.get(candidate.id) ?? 0,
        };
      })
      .filter((entry): entry is NonNullable<typeof entry> => entry !== null)
      .sort((left, right) =>
        right.paidOrders - left.paidOrders ||
        right.score - left.score ||
        left.priceDifference - right.priceDifference ||
        left.candidate.name.localeCompare(right.candidate.name, "sq"),
      )
      .slice(0, limit)
      .map((entry) => entry.candidate);
  } catch (error) {
    console.warn("Could not load related product suggestions", error);
    return [];
  }
}

export async function getProduct(productId: string): Promise<{ product: StoreProduct | null; previewMode: boolean }> {
  try {
    const response = await fetch(`${catalogURL}/${encodeURIComponent(productId)}`, {
      next: { revalidate: 60 },
      signal: AbortSignal.timeout(catalogRequestTimeoutMs),
    });
    if (response.status === 404) return { product: null, previewMode: false };
    if (!response.ok) {
      return { product: previewResult(productId).product, previewMode: true };
    }

    const result: unknown = await response.json();
    return isStoreProduct(result)
      ? { product: normalizeProduct(result), previewMode: false }
      : { product: null, previewMode: false };
  } catch {
    return { product: previewResult(productId).product, previewMode: true };
  }
}

/**
 * The search index stores no imagery or presentation details, so result cards
 * would show placeholders. Fill the missing display fields from the (cached)
 * catalog product lookups. Prices, sellers and ranking stay as search returned
 * them; a failed lookup leaves that item unchanged.
 */
export async function enrichSearchItems<T extends StoreProduct>(items: T[]): Promise<T[]> {
  const lookups = await Promise.all(items.map(async (item) => {
    if (item.imageUrls?.length) return null;
    try {
      const { product, previewMode } = await getProduct(item.id);
      return previewMode ? null : product;
    } catch {
      return null;
    }
  }));
  return items.map((item, index) => {
    const product = lookups[index];
    if (!product) return item;
    return {
      ...item,
      imageUrls: item.imageUrls?.length ? item.imageUrls : product.imageUrls,
      brandName: item.brandName ?? product.brandName,
      compareAtPriceMinor: item.compareAtPriceMinor ?? product.compareAtPriceMinor,
      estimatedDeliveryMinBusinessDays: item.estimatedDeliveryMinBusinessDays ?? product.estimatedDeliveryMinBusinessDays,
      estimatedDeliveryMaxBusinessDays: item.estimatedDeliveryMaxBusinessDays ?? product.estimatedDeliveryMaxBusinessDays,
    };
  });
}
