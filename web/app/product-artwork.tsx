"use client";

import Image from "next/image";
import { memo, useState } from "react";
import { ImageOff } from "@/components/icons";
import type { StoreProduct } from "./cart-provider";
import { safeProductImageUrls } from "./product-images";
import styles from "./product-artwork.module.css";

/**
 * Product image on a white tile (object-contain, so packshots are never cropped).
 * Falls back to a neutral placeholder when the listing has no usable image.
 * Callers size the wrapper; this fills it.
 */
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
    <div className={styles.artwork} aria-hidden="true">
      {imageUrl && failedImageUrl !== imageUrl ? (
        <Image
          className={large ? styles.imageLarge : styles.imageSmall}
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
        <div className={styles.placeholder}>
          <ImageOff className={large ? styles.placeholderIconLarge : styles.placeholderIconSmall} strokeWidth={1.5} />
          {large && <span className={styles.placeholderText}>Pa fotografi</span>}
        </div>
      )}
    </div>
  );
}

export default memo(ProductArtwork);
