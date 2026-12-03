"use client";

import Image from "next/image";
import { useState } from "react";
import { ChevronLeft, ChevronRight, ZoomIn, ZoomOut } from "@/components/icons";
import { cn } from "@/lib/cn";
import type { StoreProduct } from "./cart-provider";
import ProductArtwork from "./product-artwork";
import { safeProductImageUrls } from "./product-images";
import styles from "./product-gallery.module.css";

type ProductGalleryProps = {
  product: StoreProduct;
};

export default function ProductGallery({ product }: ProductGalleryProps) {
  const imageUrls = safeProductImageUrls(product.imageUrls);
  const [activeIndex, setActiveIndex] = useState(0);
  const [zoomed, setZoomed] = useState(false);
  const [origin, setOrigin] = useState("50% 50%");
  const [failedImages, setFailedImages] = useState<Set<string>>(() => new Set());
  const activeImage = imageUrls[activeIndex];
  const imageFailed = activeImage ? failedImages.has(activeImage) : false;

  function selectImage(index: number) {
    const count = imageUrls.length;
    setActiveIndex(((index % count) + count) % count);
    setZoomed(false);
  }

  return (
    <div className={styles.gallery}>
      {imageUrls.length > 1 && (
        <div
          className={styles.thumbs}
          role="group"
          aria-label="Fotografitë e produktit"
        >
          {imageUrls.map((imageUrl, index) => (
            <button
              className={cn(
                styles.thumb,
                index === activeIndex ? styles.thumbActive : styles.thumbIdle,
              )}
              key={imageUrl}
              type="button"
              aria-label={`Shiko fotografinë ${index + 1} nga ${imageUrls.length}`}
              aria-pressed={index === activeIndex}
              onClick={() => selectImage(index)}
            >
              <Image
                src={imageUrl}
                alt=""
                fill
                sizes="72px"
                className={styles.thumbImage}
                unoptimized
                loading="lazy"
                onError={(event) => {
                  event.currentTarget.style.visibility = "hidden";
                }}
              />
            </button>
          ))}
        </div>
      )}

      <div className={styles.stage}>
        {activeImage && !imageFailed ? (
          <>
            <button
              className={cn(styles.zoomButton, zoomed ? styles.zoomOut : styles.zoomIn)}
              type="button"
              aria-label={zoomed ? "Kthe fotografinë në madhësinë normale" : "Zmadho fotografinë e produktit"}
              aria-pressed={zoomed}
              onClick={() => setZoomed((current) => !current)}
              onKeyDown={(event) => {
                if (imageUrls.length < 2) return;
                if (event.key === "ArrowRight") selectImage(activeIndex + 1);
                if (event.key === "ArrowLeft") selectImage(activeIndex - 1);
              }}
              onPointerMove={(event) => {
                if (event.pointerType !== "mouse") return;
                const bounds = event.currentTarget.getBoundingClientRect();
                const x = Math.max(0, Math.min(100, ((event.clientX - bounds.left) / bounds.width) * 100));
                const y = Math.max(0, Math.min(100, ((event.clientY - bounds.top) / bounds.height) * 100));
                setOrigin(`${x}% ${y}%`);
              }}
            >
              <Image
                key={activeImage}
                className={styles.mainImage}
                style={{ transform: zoomed ? "scale(2)" : undefined, transformOrigin: origin }}
                src={activeImage}
                alt={`${product.name}, foto ${activeIndex + 1}`}
                fill
                priority
                sizes="(max-width: 768px) 100vw, 50vw"
                unoptimized
                onError={() => {
                  setFailedImages((current) => new Set(current).add(activeImage));
                  setZoomed(false);
                }}
              />
            </button>
            <span className={styles.zoomHint} aria-hidden="true">
              {zoomed ? <ZoomOut className={styles.smallIcon} /> : <ZoomIn className={styles.smallIcon} />}
            </span>
            {imageUrls.length > 1 && (
              <>
                <button
                  type="button"
                  className={styles.navPrev}
                  aria-label="Fotografia e mëparshme"
                  onClick={() => selectImage(activeIndex - 1)}
                >
                  <ChevronLeft className={styles.navIcon} aria-hidden="true" />
                </button>
                <button
                  type="button"
                  className={styles.navNext}
                  aria-label="Fotografia tjetër"
                  onClick={() => selectImage(activeIndex + 1)}
                >
                  <ChevronRight className={styles.navIcon} aria-hidden="true" />
                </button>
                <span className={styles.counter} aria-live="polite">
                  {activeIndex + 1} / {imageUrls.length}
                </span>
              </>
            )}
          </>
        ) : (
          <>
            <ProductArtwork product={product} large illustrativeOnly />
            {imageFailed && <p className={styles.failed} role="status">Fotografia nuk u ngarkua.</p>}
          </>
        )}
      </div>
    </div>
  );
}
