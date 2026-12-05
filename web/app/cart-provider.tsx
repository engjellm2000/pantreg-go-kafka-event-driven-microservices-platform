"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { trackProductInteraction } from "./product-interactions";

export type StoreProduct = {
  id: string;
  merchantId?: string;
  name: string;
  brandName?: string;
  description?: string;
  details?: Record<string, string>;
  sourceUrl?: string;
  priceMinor: number;
  compareAtPriceMinor?: number | null;
  estimatedDeliveryMinBusinessDays?: number | null;
  estimatedDeliveryMaxBusinessDays?: number | null;
  currency: string;
  merchantName: string;
  merchantType: "OWN" | "PARTNER";
  category: string;
  imageUrls?: string[];
  /** The seller's description of each photo (alt text), in imageUrls order; "" when not described. */
  imageAlts?: string[];
};

type CartLine = { product: StoreProduct; quantity: number };
type CartSnapshot = {
  items: CartLine[];
  revision: number;
  ready: boolean;
  storageAvailable: boolean;
};
type AddItemResult =
  | { added: true }
  | { added: false; currencies: string[] };

type CartContextValue = CartSnapshot & {
  itemCount: number;
  subtotal: number | null;
  hasMixedCurrencies: boolean;
  addItem: (product: StoreProduct) => Promise<AddItemResult>;
  adjustQuantity: (productId: string, delta: number) => Promise<void>;
  removeItem: (productId: string) => Promise<void>;
  restoreItem: (product: StoreProduct, quantity: number) => Promise<boolean>;
  removePurchasedItems: (purchased: CartLine[]) => Promise<void>;
  quantityFor: (productId: string) => number;
};

const CartContext = createContext<CartContextValue | null>(null);
const STORAGE_KEY = "shopclass-cart";
const REVISION_KEY = "shopclass-cart-revision";
const CART_LOCK_NAME = "shopclass-cart";
const CHECKOUT_INTENT_KEY = "shopclass-checkout-intent";
const GUEST_ORDER_TRACKING_KEY = "shopclass-guest-order-tracking";
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const CHECKOUT_INTENT_TTL = 24 * 60 * 60 * 1000;
const MAX_CHECKOUT_INTENTS = 20;
const serverSnapshot: CartSnapshot = {
  items: [],
  revision: 0,
  ready: false,
  storageAvailable: true,
};
let browserSnapshot: CartSnapshot | null = null;
const volatileCheckoutIntents = new Map<string, { key: string; createdAt: number }>();
const listeners = new Set<() => void>();

function readCart(value: string | null): CartLine[] {
  if (!value) return [];

  let parsed: unknown;
  try {
    parsed = JSON.parse(value);
  } catch {
    return [];
  }
  if (!Array.isArray(parsed)) return [];

  return parsed.filter((line): line is CartLine => {
    const product = line?.product;
    return (
      typeof product?.id === "string" &&
      typeof product?.name === "string" &&
      (product?.brandName === undefined || typeof product.brandName === "string") &&
      (product?.description === undefined || typeof product.description === "string") &&
      (product?.sourceUrl === undefined || typeof product.sourceUrl === "string") &&
      (product?.details === undefined ||
        (typeof product.details === "object" && product.details !== null &&
          !Array.isArray(product.details) &&
          Object.values(product.details).every((value) => typeof value === "string"))) &&
      typeof product?.priceMinor === "number" &&
      Number.isFinite(product.priceMinor) &&
      product.priceMinor >= 0 &&
      typeof product?.currency === "string" &&
      typeof product?.merchantName === "string" &&
      (product?.merchantType === "OWN" || product?.merchantType === "PARTNER") &&
      typeof product?.category === "string" &&
      Number.isInteger(line.quantity) &&
      line.quantity > 0 &&
      line.quantity <= 99
    );
  }).map((line) => line.product.currency === "ALL"
    ? { ...line, product: { ...line.product, currency: "EUR" } }
    : line);
}

function getSnapshot(): CartSnapshot {
  if (typeof window === "undefined") return serverSnapshot;
  if (browserSnapshot) return browserSnapshot;

  try {
    browserSnapshot = {
      items: readCart(window.localStorage.getItem(STORAGE_KEY)),
      revision: readRevision(window.localStorage.getItem(REVISION_KEY)),
      ready: true,
      storageAvailable: true,
    };
  } catch {
    browserSnapshot = { items: [], revision: 0, ready: true, storageAvailable: false };
  }
  return browserSnapshot;
}

function readRevision(value: string | null) {
  const revision = Number(value);
  return Number.isSafeInteger(revision) && revision >= 0 ? revision : 0;
}

function getServerSnapshot() {
  return serverSnapshot;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  const handleStorage = (event: StorageEvent) => {
    if (event.key !== STORAGE_KEY && event.key !== REVISION_KEY && event.key !== null) return;
    browserSnapshot = null;
    listeners.forEach((notify) => notify());
  };
  window.addEventListener("storage", handleStorage);

  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", handleStorage);
  };
}

function commit(items: CartLine[], changed: boolean) {
  let storageAvailable = true;
  const currentRevision = browserSnapshot?.revision ?? 0;
  let revision = currentRevision;
  try {
    revision = Math.max(
      revision,
      readRevision(window.localStorage.getItem(REVISION_KEY)),
    ) + Number(changed);
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(items));
    window.localStorage.setItem(REVISION_KEY, String(revision));
  } catch {
    storageAvailable = false;
    if (changed) revision = currentRevision + 1;
  }

  browserSnapshot = { items, revision, ready: true, storageAvailable };
  listeners.forEach((listener) => listener());
}

async function mutateCart<T>(
  update: (items: CartLine[]) => { items: CartLine[]; result: T },
): Promise<T> {
  const run = () => {
    let current: CartLine[];
    try {
      current = readCart(window.localStorage.getItem(STORAGE_KEY));
    } catch {
      current = getSnapshot().items;
    }
    const { items, result } = update(current);
    commit(items, JSON.stringify(current) !== JSON.stringify(items));
    return result;
  };

  // Web Locks serialize cart read-modify-write operations across tabs.
  if (typeof navigator !== "undefined" && navigator.locks) {
    return navigator.locks.request(CART_LOCK_NAME, run);
  }
  return run();
}

export async function getCheckoutIdempotencyKey(fingerprint: string) {
  const run = () => {
    const now = Date.now();
    const intents = new Map<string, { key: string; createdAt: number }>();
    try {
      const serialized = window.localStorage.getItem(CHECKOUT_INTENT_KEY);
      if (serialized) {
        try {
          const stored: unknown = JSON.parse(serialized);
          if (stored && typeof stored === "object") {
            for (const [storedFingerprint, value] of Object.entries(stored)) {
              if (
                value &&
                typeof value === "object" &&
                "key" in value &&
                typeof value.key === "string" &&
                UUID_PATTERN.test(value.key) &&
                "createdAt" in value &&
                typeof value.createdAt === "number" &&
                now - value.createdAt < CHECKOUT_INTENT_TTL
              ) {
                intents.set(storedFingerprint, { key: value.key, createdAt: value.createdAt });
              }
            }
          }
        } catch {
          // Replace malformed checkout intent data with a new intent map.
        }
      }

      const current = intents.get(fingerprint);
      if (current) return current.key;

      const volatile = volatileCheckoutIntents.get(fingerprint);
      if (volatile && now - volatile.createdAt < CHECKOUT_INTENT_TTL) {
        return volatile.key;
      }

      const key = crypto.randomUUID();
      const intent = { key, createdAt: now };
      intents.set(fingerprint, intent);
      volatileCheckoutIntents.set(fingerprint, intent);
      const retained = [...intents.entries()]
        .sort((left, right) => left[1].createdAt - right[1].createdAt)
        .slice(-MAX_CHECKOUT_INTENTS);
      window.localStorage.setItem(CHECKOUT_INTENT_KEY, JSON.stringify(Object.fromEntries(retained)));
      return key;
    } catch {
      const volatile = volatileCheckoutIntents.get(fingerprint);
      if (volatile && now - volatile.createdAt < CHECKOUT_INTENT_TTL) {
        return volatile.key;
      }
      const key = crypto.randomUUID();
      volatileCheckoutIntents.set(fingerprint, { key, createdAt: now });
      return key;
    }
  };

  if (typeof navigator !== "undefined" && navigator.locks) {
    return navigator.locks.request(`${CART_LOCK_NAME}-checkout`, run);
  }
  return run();
}

type GuestOrderTracking = { checkoutId: string; key: string; createdAt: number };

export function saveGuestOrderTracking(checkoutId: string, key: string) {
  if (typeof window === "undefined" || !UUID_PATTERN.test(key)) return;
  const now = Date.now();
  let records: GuestOrderTracking[] = [];
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(GUEST_ORDER_TRACKING_KEY) ?? "[]");
    if (Array.isArray(parsed)) {
      records = parsed.filter((item): item is GuestOrderTracking =>
        !!item &&
        typeof item === "object" &&
        typeof item.checkoutId === "string" &&
        typeof item.key === "string" &&
        UUID_PATTERN.test(item.key) &&
        typeof item.createdAt === "number");
    }
  } catch {
    records = [];
  }
  records = [
    ...records.filter((item) => item.checkoutId !== checkoutId),
    { checkoutId, key, createdAt: now },
  ].sort((left, right) => left.createdAt - right.createdAt).slice(-20);
  try {
    window.localStorage.setItem(GUEST_ORDER_TRACKING_KEY, JSON.stringify(records));
  } catch {
    // Tracking remains available in the current checkout confirmation.
  }
}

export function getGuestOrderTracking(checkoutId: string): GuestOrderTracking | null {
  if (typeof window === "undefined") return null;
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(GUEST_ORDER_TRACKING_KEY) ?? "[]");
    if (!Array.isArray(parsed)) return null;
    const record = parsed.find((item) =>
      !!item &&
      typeof item === "object" &&
      item.checkoutId === checkoutId &&
      typeof item.key === "string" &&
      UUID_PATTERN.test(item.key));
    return record && typeof record.createdAt === "number"
      ? record as GuestOrderTracking
      : null;
  } catch {
    return null;
  }
}

export function CartProvider({ children }: { children: ReactNode }) {
  const snapshot = useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);

  const addItem = useCallback((product: StoreProduct) => {
    return mutateCart<AddItemResult>((current) => {
      if (current.some((line) => line.product.currency !== product.currency)) {
        return {
          items: current,
          result: { added: false, currencies: [...new Set(current.map((line) => line.product.currency))] },
        };
      }

      const existing = current.find((line) => line.product.id === product.id);
      const items = existing
        ? current.map((line) =>
            line.product.id === product.id
              ? { ...line, quantity: Math.min(line.quantity + 1, 99) }
              : line,
          )
        : [...current, { product, quantity: 1 }];
      return { items, result: { added: true } };
    }).then((result) => {
      // Counted for the seller's statistics (once per session and product).
      if (result.added) trackProductInteraction(product.id, "cart");
      return result;
    });
  }, []);

  const adjustQuantity = useCallback((productId: string, delta: number) => {
    return mutateCart((current) => ({
      items: current.map((line) =>
        line.product.id === productId
          ? { ...line, quantity: Math.max(1, Math.min(99, line.quantity + delta)) }
          : line,
      ),
      result: undefined,
    }));
  }, []);

  const removeItem = useCallback((productId: string) => {
    return mutateCart((current) => ({
      items: current.filter((line) => line.product.id !== productId),
      result: undefined,
    }));
  }, []);

  const restoreItem = useCallback((product: StoreProduct, quantity: number) => {
    return mutateCart<boolean>((current) => {
      if (current.some((line) => line.product.currency !== product.currency)) {
        return { items: current, result: false };
      }
      const existing = current.find((line) => line.product.id === product.id);
      const items = existing
        ? current.map((line) =>
            line.product.id === product.id
              ? { ...line, quantity: Math.min(99, line.quantity + quantity) }
              : line,
          )
        : [...current, { product, quantity: Math.min(99, quantity) }];
      return { items, result: true };
    });
  }, []);

  const removePurchasedItems = useCallback((purchased: CartLine[]) => {
    return mutateCart((current) => {
      const quantitiesToRemove = new Map<string, number>();
      for (const line of purchased) {
        quantitiesToRemove.set(
          line.product.id,
          (quantitiesToRemove.get(line.product.id) ?? 0) + line.quantity,
        );
      }

      const items: CartLine[] = [];
      for (const line of current) {
        const remainingToRemove = quantitiesToRemove.get(line.product.id) ?? 0;
        const removed = Math.min(line.quantity, remainingToRemove);
        const remainingQuantity = line.quantity - removed;
        quantitiesToRemove.set(line.product.id, remainingToRemove - removed);
        if (remainingQuantity > 0) items.push({ ...line, quantity: remainingQuantity });
      }
      return { items, result: undefined };
    });
  }, []);

  const value = useMemo<CartContextValue>(
    () => {
      const currency = snapshot.items[0]?.product.currency;
      const hasMixedCurrencies = snapshot.items.some((line) => line.product.currency !== currency);

      return {
        ...snapshot,
        itemCount: snapshot.items.reduce((total, line) => total + line.quantity, 0),
        subtotal: hasMixedCurrencies
          ? null
          : snapshot.items.reduce(
              (total, line) => total + line.product.priceMinor * line.quantity,
              0,
            ),
        hasMixedCurrencies,
        addItem,
        adjustQuantity,
        removeItem,
        restoreItem,
        removePurchasedItems,
        quantityFor: (productId) =>
          snapshot.items.find((line) => line.product.id === productId)?.quantity ?? 0,
      };
    },
    [snapshot, addItem, adjustQuantity, removeItem, restoreItem, removePurchasedItems],
  );

  return <CartContext.Provider value={value}>{children}</CartContext.Provider>;
}

export function useCart() {
  const cart = useContext(CartContext);
  if (!cart) throw new Error("useCart must be used within CartProvider");
  return cart;
}
