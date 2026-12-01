"use client";

import Image from "next/image";
import { useState } from "react";
import type { StoreProduct } from "./cart-provider";
import ProductArtwork from "./product-artwork";
import { safeProductImageUrls } from "./product-images";

type ProductGalleryProps = {
  product: StoreProduct;
};

export default function ProductGallery({ product }: ProductGalleryProps) {
  const imageUrls = safeProductImageUrls(product.imageUrls);
  const [activeIndex, setActiveIndex] = useState(0);
  const [zoomed, setZoomed] = useState(false);
  const [failedImages, setFailedImages] = useState<Set<string>>(() => new Set());
  const activeImage = imageUrls[activeIndex];
  const imageFailed = activeImage ? failedImages.has(activeImage) : false;

  function selectImage(index: number) {
    setActiveIndex(index);
    setZoomed(false);
  }

  return (
    <div className="product-gallery">
      {activeImage && !imageFailed ? (
        <button
          className={`product-gallery-stage${zoomed ? " is-zoomed" : ""}`}
          type="button"
          aria-label={zoomed ? "Kthe fotografinë në madhësinë normale" : "Zmadho fotografinë e produktit"}
          aria-pressed={zoomed}
          onClick={() => setZoomed((current) => !current)}
          onPointerMove={(event) => {
            if (event.pointerType !== "mouse") return;
            const bounds = event.currentTarget.getBoundingClientRect();
            const x = Math.max(0, Math.min(100, ((event.clientX - bounds.left) / bounds.width) * 100));
            const y = Math.max(0, Math.min(100, ((event.clientY - bounds.top) / bounds.height) * 100));
            event.currentTarget.style.setProperty("--zoom-x", `${x}%`);
            event.currentTarget.style.setProperty("--zoom-y", `${y}%`);
          }}
        >
          <Image
            key={activeImage}
            className="product-gallery-image"
            src={activeImage}
            alt={`${product.name}, foto ${activeIndex + 1}`}
            fill
            sizes="(max-width: 640px) 100vw, (max-width: 900px) 90vw, 55vw"
            unoptimized
            onError={() => {
              setFailedImages((current) => new Set(current).add(activeImage));
              setZoomed(false);
            }}
          />
          <span className="gallery-zoom-hint" aria-hidden="true">
            {zoomed ? "−" : "+"}
          </span>
        </button>
      ) : (
        <div className="product-gallery-fallback">
          <ProductArtwork product={product} large illustrativeOnly />
          {imageFailed && <p role="status">Fotografia nuk u ngarkua.</p>}
        </div>
      )}

      {imageUrls.length > 1 && (
        <div className="product-gallery-thumbnails" role="group" aria-label="Fotografitë e produktit">
          {imageUrls.map((imageUrl, index) => (
            <button
              className={`product-gallery-thumbnail${index === activeIndex ? " is-active" : ""}`}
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
                sizes="76px"
                unoptimized
                loading="lazy"
                onError={(event) => {
                  event.currentTarget.style.visibility = "hidden";
                }}
              />
            </button>
          ))}
          <span className="product-gallery-count" aria-live="polite">
            {activeIndex + 1} / {imageUrls.length}
          </span>
        </div>
      )}
    </div>
  );
}
