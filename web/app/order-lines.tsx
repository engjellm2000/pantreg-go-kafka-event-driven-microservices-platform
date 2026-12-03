"use client";

import Image from "next/image";
import Link from "next/link";
import { useEffect, useState } from "react";
import { ImageOff } from "@/components/icons";
import { formatPrice } from "./format-price";
import { safeProductImageUrls } from "./product-images";

export type OrderLine = {
  productId: string;
  name: string;
  quantity: number;
  unitPriceMinor: number;
  merchantName?: string;
};

export type AccountOrder = {
  id: string;
  status: string;
  paymentMethod?: string;
  totalMinor?: number;
  currency?: string;
  createdAt?: string;
  lines?: OrderLine[];
};

// One catalogue lookup per product per page view, shared by every thumbnail.
const imageRequests = new Map<string, Promise<string | null>>();

function productImage(productId: string) {
  let request = imageRequests.get(productId);
  if (!request) {
    request = fetch(`/api/products/${encodeURIComponent(productId)}`)
      .then(async (response) => {
        if (!response.ok) return null;
        const product = await response.json() as { imageUrls?: unknown };
        return safeProductImageUrls(product.imageUrls)[0] ?? null;
      })
      .catch(() => null);
    imageRequests.set(productId, request);
  }
  return request;
}

export function OrderLineThumbnail({ productId, size = 56 }: { productId: string; size?: number }) {
  const [image, setImage] = useState<string | null | undefined>(undefined);
  useEffect(() => {
    let active = true;
    void productImage(productId).then((url) => { if (active) setImage(url); });
    return () => { active = false; };
  }, [productId]);
  return (
    <span
      className="relative grid shrink-0 place-items-center overflow-hidden rounded-md border border-line bg-white"
      style={{ width: size, height: size }}
      aria-hidden="true"
    >
      {image ? (
        <Image src={image} alt="" fill sizes={`${size}px`} className="object-contain p-1" unoptimized />
      ) : image === null ? (
        <ImageOff className="size-5 text-line-strong" />
      ) : (
        <span className="size-full animate-pulse bg-canvas" />
      )}
    </span>
  );
}

/** Formats an order date the way Albanian customers read it: 1 dhj 2026. */
export function orderDate(value?: string) {
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : new Intl.DateTimeFormat("sq-AL", { dateStyle: "medium" }).format(date);
}

export function OrderLineList({ lines, currency }: { lines: OrderLine[]; currency: string }) {
  return (
    <ul className="divide-y divide-line">
      {lines.map((line) => (
        <li key={line.productId} className="flex items-center gap-3 py-3">
          <OrderLineThumbnail productId={line.productId} />
          <span className="min-w-0 flex-1">
            <Link href={`/products/${encodeURIComponent(line.productId)}`} className="line-clamp-2 text-[14px] font-medium text-ink hover:text-brand-700 hover:underline">
              {line.name || line.productId}
            </Link>
            <span className="block text-[12.5px] text-muted">
              {line.quantity} × {formatPrice(line.unitPriceMinor, currency)}
              {line.merchantName ? ` · ${line.merchantName}` : ""}
            </span>
          </span>
          <span className="tabular shrink-0 text-[14px] font-semibold text-ink">{formatPrice(line.unitPriceMinor * line.quantity, currency)}</span>
        </li>
      ))}
    </ul>
  );
}
