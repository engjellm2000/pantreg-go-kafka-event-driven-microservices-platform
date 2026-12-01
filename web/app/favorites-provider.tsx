"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { usePathname } from "next/navigation";
import type { StoreProduct } from "./cart-provider";
import { safeProductImageUrls } from "./product-images";

const FAVORITES_KEY = "shopclass-favorites";
const MAX_FAVORITES = 100;
const EMPTY_PRODUCT_IDS: string[] = [];
type FavoritesAuthStatus = "loading" | "authenticated" | "guest" | "error";
type StoredFavorites = {
  scope: string;
  items: StoreProduct[];
  storageAvailable: boolean;
};
type Wishlist = {
  scope: string;
  productIds: string[];
  pendingIds: string[];
  ready: boolean;
  error: string;
};

type FavoritesContextValue = {
  items: StoreProduct[];
  productIds: string[];
  pendingIds: string[];
  ready: boolean;
  storageAvailable: boolean;
  authStatus: FavoritesAuthStatus;
  error: string;
  toggleFavorite: (product: StoreProduct) => Promise<boolean>;
  removeFavorite: (productId: string) => Promise<boolean>;
  refresh: () => void;
  isFavorite: (productId: string) => boolean;
};

function isStoreProduct(value: unknown): value is StoreProduct {
  if (!value || typeof value !== "object") return false;
  const product = value as Record<string, unknown>;
  return typeof product.id === "string"
    && typeof product.name === "string"
    && typeof product.priceMinor === "number"
    && Number.isFinite(product.priceMinor)
    && product.priceMinor >= 0
    && typeof product.currency === "string"
    && typeof product.merchantName === "string"
    && (product.merchantType === "OWN" || product.merchantType === "PARTNER")
    && typeof product.category === "string"
    && (product.brandName === undefined || typeof product.brandName === "string")
    && (product.description === undefined || typeof product.description === "string")
    && (product.sourceUrl === undefined || typeof product.sourceUrl === "string")
    && (product.details === undefined ||
      (typeof product.details === "object" && product.details !== null &&
        !Array.isArray(product.details) &&
        Object.values(product.details).every((value) => typeof value === "string")));
}

function readFavorites(value: string | null): StoreProduct[] {
  if (!value) return [];
  try {
    const parsed: unknown = JSON.parse(value);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(isStoreProduct).map((product) => ({
      ...product,
      imageUrls: safeProductImageUrls(product.imageUrls),
    }));
  } catch {
    return [];
  }
}

function productIdsFrom(value: unknown): string[] {
  if (!value || typeof value !== "object" || !Array.isArray((value as { productIds?: unknown }).productIds)) {
    throw new Error("Wishlist response is invalid.");
  }
  const ids = (value as { productIds: unknown[] }).productIds;
  if (ids.length > MAX_FAVORITES || ids.some((id) => typeof id !== "string" || !id)) {
    throw new Error("Wishlist response is invalid.");
  }
  return [...new Set(ids as string[])];
}

async function loadProduct(productId: string, signal: AbortSignal): Promise<StoreProduct | null> {
  try {
    const response = await fetch(`/api/products/${encodeURIComponent(productId)}`, {
      cache: "no-store",
      signal: AbortSignal.any([signal, AbortSignal.timeout(3_500)]),
    });
    if (!response.ok) return null;
    const product: unknown = await response.json();
    return isStoreProduct(product) && product.id === productId
      ? { ...product, imageUrls: safeProductImageUrls(product.imageUrls) }
      : null;
  } catch {
    return null;
  }
}

async function hydrateProducts(
  productIds: string[],
  cached: StoreProduct[],
  signal: AbortSignal,
): Promise<StoreProduct[]> {
  const cacheById = new Map(cached.map((product) => [product.id, product]));
  const output = new Map<string, StoreProduct>();
  let nextIndex = 0;
  const workers = Array.from({ length: Math.min(8, productIds.length) }, async () => {
    while (nextIndex < productIds.length) {
      const productId = productIds[nextIndex++];
      const product = await loadProduct(productId, signal);
      if (product) output.set(productId, product);
      else {
        const fallback = cacheById.get(productId);
        if (fallback) output.set(productId, fallback);
      }
    }
  });
  await Promise.all(workers);
  return productIds.flatMap((id) => {
    const product = output.get(id);
    return product ? [product] : [];
  });
}

const FavoritesContext = createContext<FavoritesContextValue | null>(null);

export function FavoritesProvider({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const [identity, setIdentity] = useState<{
    pathname: string;
    status: Exclude<FavoritesAuthStatus, "loading">;
    userId?: string;
  } | null>(null);
  const [stored, setStored] = useState<StoredFavorites | null>(null);
  const [wishlist, setWishlist] = useState<Wishlist | null>(null);
  const [loadRevision, setLoadRevision] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    let active = true;

    async function checkIdentity() {
      try {
        const response = await fetch("/api/auth/me", {
          cache: "no-store",
          signal: controller.signal,
        });
        if (response.status === 401) {
          if (active) setIdentity({ pathname, status: "guest" });
          return;
        }
        if (!response.ok) throw new Error("account-unavailable");
        const account: unknown = await response.json();
        if (!account || typeof account !== "object" ||
          typeof (account as { id?: unknown }).id !== "string" ||
          !(account as { id: string }).id) {
          throw new Error("invalid-account");
        }
        if (active) {
          setIdentity({
            pathname,
            status: "authenticated",
            userId: (account as { id: string }).id,
          });
        }
      } catch {
        if (active && !controller.signal.aborted) {
          setIdentity({ pathname, status: "error" });
        }
      }
    }

    void checkIdentity();
    return () => {
      active = false;
      controller.abort();
    };
  }, [pathname]);

  const authStatus: FavoritesAuthStatus =
    identity?.pathname === pathname ? identity.status : "loading";
  const storageScope = authStatus === "authenticated" && identity?.userId
    ? `${FAVORITES_KEY}:${encodeURIComponent(identity.userId)}`
    : null;

  useEffect(() => {
    if (authStatus !== "authenticated" || !storageScope) return;
    const scope = storageScope;
    const controller = new AbortController();
    let active = true;
    let cached: StoreProduct[] = [];
    let storageAvailable = true;
    try {
      cached = readFavorites(window.localStorage.getItem(scope));
    } catch {
      storageAvailable = false;
    }
    setStored({ scope, items: cached, storageAvailable });
    setWishlist({ scope, productIds: [], pendingIds: [], ready: false, error: "" });

    async function load() {
      try {
        let response = await fetch("/api/wishlist", {
          cache: "no-store",
          signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5_000)]),
        });
        if (!response.ok) throw new Error("Lista e dëshirave nuk u ngarkua. Provo përsëri.");
        let productIds = productIdsFrom(await response.json());
        const legacyIds = cached.map((product) => product.id).filter((id) => !productIds.includes(id));
        let migrationError = "";
        let legacyToMigrate = legacyIds;
        if (legacyIds.length) {
          const availableSlots = Math.max(0, MAX_FAVORITES - productIds.length);
          legacyToMigrate = legacyIds.slice(0, availableSlots);
          if (legacyIds.length > availableSlots) {
            migrationError = "Disa produkte mbeten në këtë pajisje: lista e dëshirave mund të ketë deri në 100 produkte.";
          }
          if (legacyToMigrate.length) {
            const migration = await fetch("/api/wishlist", {
              method: "POST",
              headers: { "content-type": "application/json" },
              body: JSON.stringify({ productIds: legacyToMigrate }),
              signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5_000)]),
            });
            if (migration.ok) {
              response = await fetch("/api/wishlist", {
                cache: "no-store",
                signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5_000)]),
              });
              if (!response.ok) throw new Error("Lista e dëshirave nuk u rifreskua. Provo përsëri.");
              productIds = productIdsFrom(await response.json());
            } else {
              migrationError ||= "Disa produkte të ruajtura më parë nuk u transferuan. Provo përsëri.";
            }
          }
        }
        const hydrated = await hydrateProducts(productIds, cached, controller.signal);
        if (!active) return;
        const syncedIds = new Set(productIds);
        const retainedLocalProducts = cached.filter((product) => !syncedIds.has(product.id));
        if (!migrationError && legacyToMigrate.length < legacyIds.length) {
          migrationError = "Disa produkte mbeten të ruajtura vetëm në këtë pajisje.";
        }
        const cachedProducts = [...hydrated, ...retainedLocalProducts];
        let nextStorageAvailable = storageAvailable;
        try {
          window.localStorage.setItem(scope, JSON.stringify(cachedProducts));
          nextStorageAvailable = true;
        } catch {
          nextStorageAvailable = false;
        }
        setWishlist({ scope, productIds, pendingIds: [], ready: true, error: migrationError });
        setStored({ scope, items: cachedProducts, storageAvailable: nextStorageAvailable });
      } catch (error) {
        if (!active || controller.signal.aborted) return;
        setWishlist({
          scope,
          productIds: [],
          pendingIds: [],
          ready: true,
          error: error instanceof Error ? error.message : "Lista e dëshirave nuk u ngarkua. Provo përsëri.",
        });
      }
    }

    void load();
    return () => {
      active = false;
      controller.abort();
    };
  }, [authStatus, storageScope, loadRevision]);

  const ready = authStatus === "guest" ||
    (authStatus === "authenticated" && wishlist?.scope === storageScope && wishlist.ready);
  const productIds = useMemo(() => authStatus === "authenticated" && wishlist?.scope === storageScope
    ? wishlist.productIds
    : EMPTY_PRODUCT_IDS, [authStatus, storageScope, wishlist]);
  const items = useMemo(() => {
    const cachedById = new Map((stored?.scope === storageScope ? stored.items : []).map((product) => [product.id, product]));
    return productIds.flatMap((id) => {
      const product = cachedById.get(id);
      return product ? [product] : [];
    });
  }, [productIds, storageScope, stored]);
  const storageAvailable = authStatus !== "authenticated" ||
    stored?.scope !== storageScope || stored.storageAvailable;

  const mutateFavorite = useCallback(async (productId: string, product?: StoreProduct): Promise<boolean> => {
    if (authStatus !== "authenticated" || !storageScope || !ready ||
        wishlist?.scope !== storageScope || wishlist.pendingIds.includes(productId)) return false;
    const removing = wishlist.productIds.includes(productId);
    setWishlist((current) => current?.scope === storageScope
      ? { ...current, pendingIds: [...current.pendingIds, productId], error: "" }
      : current);
    try {
      const response = await fetch(`/api/wishlist/${encodeURIComponent(productId)}`, {
        method: removing ? "DELETE" : "PUT",
        cache: "no-store",
      });
      if (!response.ok) throw new Error(removing
        ? "Produkti nuk u hoq nga lista. Provo përsëri."
        : "Produkti nuk u ruajt. Provo përsëri.");
      const nextIds = removing
        ? wishlist.productIds.filter((id) => id !== productId)
        : [productId, ...wishlist.productIds.filter((id) => id !== productId)];
      const cachedItems = stored?.scope === storageScope ? stored.items : items;
      const nextItems = removing
        ? cachedItems.filter((item) => item.id !== productId)
        : product ? [product, ...cachedItems.filter((item) => item.id !== productId)] : cachedItems;
      setWishlist((current) => current?.scope === storageScope
        ? { ...current, productIds: nextIds, pendingIds: current.pendingIds.filter((id) => id !== productId), error: "" }
        : current);
      setStored({ scope: storageScope, items: nextItems, storageAvailable: true });
      try {
        window.localStorage.setItem(storageScope, JSON.stringify(nextItems));
      } catch {
        setStored({ scope: storageScope, items: nextItems, storageAvailable: false });
      }
      return true;
    } catch (error) {
      setWishlist((current) => current?.scope === storageScope
        ? {
          ...current,
          pendingIds: current.pendingIds.filter((id) => id !== productId),
          error: error instanceof Error ? error.message : "Lista e dëshirave nuk u përditësua. Provo përsëri.",
        }
        : current);
      return false;
    }
  }, [authStatus, items, ready, storageScope, stored, wishlist]);

  const toggleFavorite = useCallback((product: StoreProduct) =>
    mutateFavorite(product.id, product), [mutateFavorite]);
  const removeFavorite = useCallback((productId: string) =>
    mutateFavorite(productId), [mutateFavorite]);
  const refresh = useCallback(() => setLoadRevision((revision) => revision + 1), []);

  const value = useMemo<FavoritesContextValue>(() => ({
    items,
    productIds,
    pendingIds: wishlist?.scope === storageScope ? wishlist.pendingIds : EMPTY_PRODUCT_IDS,
    ready,
    storageAvailable,
    authStatus,
    error: wishlist?.scope === storageScope ? wishlist.error : "",
    toggleFavorite,
    removeFavorite,
    refresh,
    isFavorite: (productId) => productIds.includes(productId),
  }), [items, productIds, wishlist, storageScope, ready, storageAvailable, authStatus, toggleFavorite, removeFavorite, refresh]);

  return <FavoritesContext.Provider value={value}>{children}</FavoritesContext.Provider>;
}

export function useFavorites() {
  const favorites = useContext(FavoritesContext);
  if (!favorites) throw new Error("useFavorites must be used within FavoritesProvider");
  return favorites;
}
