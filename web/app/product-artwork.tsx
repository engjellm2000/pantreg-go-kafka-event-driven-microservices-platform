"use client";

import Image from "next/image";
import { memo, useState } from "react";
import type { StoreProduct } from "./cart-provider";
import { safeProductImageUrls } from "./product-images";

function categoryTone(category: string) {
  const value = category.toLocaleLowerCase("sq");
  if (value.includes("teknologji") || value.includes("technology")) return "olive";
  if (value.includes("modë") || value.includes("mode") || value.includes("beauty") || value.includes("bukuri")) return "oxblood";
  return "saddle";
}

function ProductArtwork({
  product,
  large = false,
  illustrativeOnly = false,
  onImageStatus,
}: {
  product: StoreProduct;
  large?: boolean;
  illustrativeOnly?: boolean;
  onImageStatus?: (status: "loaded" | "error") => void;
}) {
  const imageUrl = illustrativeOnly ? undefined : safeProductImageUrls(product.imageUrls)[0];
  const [failedImageUrl, setFailedImageUrl] = useState<string | null>(null);

  return (
    <div className={`product-artwork art-${categoryTone(product.category)}${large ? " large" : ""}`} aria-hidden="true">
      {imageUrl && failedImageUrl !== imageUrl ? (
        <Image
          className="product-artwork-image"
          src={imageUrl}
          alt=""
          fill
          sizes={large ? "(max-width: 640px) 100vw, 55vw" : "(max-width: 640px) 48vw, 280px"}
          unoptimized
          loading="lazy"
          onLoad={() => onImageStatus?.("loaded")}
          onError={() => {
            setFailedImageUrl(imageUrl);
            onImageStatus?.("error");
          }}
        />
      ) : (
        <>
          <span className="artwork-caption">SHOPCLASS <i /> {product.category}</span>
          <svg viewBox="0 0 360 280" fill="none">
            <circle className="artwork-ring" cx="188" cy="142" r="95" />
            <circle className="artwork-disc" cx="188" cy="142" r="61" />
            <path className="artwork-line" d="M37 200c51-43 92-64 151-58s97 31 137 3" />
            <path className="artwork-line fine" d="M64 70c44 22 80 28 126 21 41-6 69-2 104 18" />
            <path className="artwork-mark" d="M165 142h46m-23-23v46" />
          </svg>
          <span className="artwork-index">{product.merchantType === "OWN" ? "SC" : "MK"}</span>
        </>
      )}
    </div>
  );
}

export default memo(ProductArtwork);
