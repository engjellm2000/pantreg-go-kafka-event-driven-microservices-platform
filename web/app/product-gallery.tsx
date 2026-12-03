"use client";

import Image from "next/image";
import { useState } from "react";
import { ChevronLeft, ChevronRight, ZoomIn, ZoomOut } from "@/components/icons";
import { cn } from "@/lib/cn";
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
    <div className="flex flex-col-reverse gap-3 md:flex-row">
      {imageUrls.length > 1 && (
        <div
          className="scrollbar-none flex gap-2 overflow-x-auto md:max-h-[560px] md:w-[72px] md:shrink-0 md:flex-col md:overflow-y-auto md:overflow-x-visible"
          role="group"
          aria-label="Fotografitë e produktit"
        >
          {imageUrls.map((imageUrl, index) => (
            <button
              className={cn(
                "relative size-16 shrink-0 overflow-hidden rounded-md border-2 bg-white md:size-[72px]",
                index === activeIndex ? "border-brand-700" : "border-line hover:border-line-strong",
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
                className="object-contain p-1"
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

      <div className="relative aspect-square min-w-0 flex-1 overflow-hidden rounded-lg border border-line bg-white">
        {activeImage && !imageFailed ? (
          <>
            <button
              className={cn("absolute inset-0 block overflow-hidden", zoomed ? "cursor-zoom-out" : "cursor-zoom-in")}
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
                className="object-contain p-6 transition-transform duration-200 sm:p-10"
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
            <span className="pointer-events-none absolute bottom-3 right-3 grid size-9 place-items-center rounded-full border border-line bg-surface/95 text-ink-soft shadow-card" aria-hidden="true">
              {zoomed ? <ZoomOut className="size-4" /> : <ZoomIn className="size-4" />}
            </span>
            {imageUrls.length > 1 && (
              <>
                <button
                  type="button"
                  className="absolute left-3 top-1/2 grid size-10 -translate-y-1/2 place-items-center rounded-full border border-line bg-surface/95 text-ink shadow-card hover:bg-surface"
                  aria-label="Fotografia e mëparshme"
                  onClick={() => selectImage(activeIndex - 1)}
                >
                  <ChevronLeft className="size-5" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  className="absolute right-3 top-1/2 grid size-10 -translate-y-1/2 place-items-center rounded-full border border-line bg-surface/95 text-ink shadow-card hover:bg-surface"
                  aria-label="Fotografia tjetër"
                  onClick={() => selectImage(activeIndex + 1)}
                >
                  <ChevronRight className="size-5" aria-hidden="true" />
                </button>
                <span className="tabular absolute bottom-3 left-3 rounded-full bg-ink/75 px-2.5 py-1 text-[12px] font-medium text-white" aria-live="polite">
                  {activeIndex + 1} / {imageUrls.length}
                </span>
              </>
            )}
          </>
        ) : (
          <>
            <ProductArtwork product={product} large illustrativeOnly />
            {imageFailed && <p className="absolute inset-x-0 bottom-4 text-center text-[13px] text-muted" role="status">Fotografia nuk u ngarkua.</p>}
          </>
        )}
      </div>
    </div>
  );
}
