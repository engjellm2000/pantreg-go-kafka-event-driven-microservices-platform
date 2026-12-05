"use client";

import Image from "next/image";
import { useRef, useState, type PointerEvent } from "react";
import { ChevronLeft, ChevronRight, Maximize2, X, ZoomIn, ZoomOut } from "@/components/icons";
import { cn } from "@/lib/cn";
import type { StoreProduct } from "./cart-provider";
import ProductArtwork from "./product-artwork";
import { safeProductPhotos } from "./product-images";
import styles from "./product-gallery.module.css";

type ProductGalleryProps = {
  product: StoreProduct;
};

export default function ProductGallery({ product }: ProductGalleryProps) {
  const photos = safeProductPhotos(product.imageUrls, product.imageAlts);
  const imageUrls = photos.map((photo) => photo.url);
  // The seller's description of the photo, or the product's name and number.
  const altText = (index: number) =>
    photos[index]?.alt ? `${product.name}: ${photos[index].alt}` : `${product.name}, foto ${index + 1}`;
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

  // Swiping sideways on a touch screen changes photo; the tap that ends a
  // swipe must not also toggle zoom.
  const swipe = useRef<{ x: number; y: number } | null>(null);
  const swiped = useRef(false);
  const onPointerDown = (event: PointerEvent) => {
    if (event.pointerType !== "mouse") swipe.current = { x: event.clientX, y: event.clientY };
    swiped.current = false;
  };
  const onPointerUp = (event: PointerEvent) => {
    const start = swipe.current;
    swipe.current = null;
    if (!start || imageUrls.length < 2 || zoomed) return;
    const dx = event.clientX - start.x;
    const dy = event.clientY - start.y;
    if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy) * 1.5) {
      swiped.current = true;
      selectImage(activeIndex + (dx < 0 ? 1 : -1));
    }
  };
  const onArrowKeys = (event: { key: string; preventDefault: () => void }) => {
    if (imageUrls.length < 2) return;
    if (event.key === "ArrowRight") { event.preventDefault(); selectImage(activeIndex + 1); }
    if (event.key === "ArrowLeft") { event.preventDefault(); selectImage(activeIndex - 1); }
  };

  // Full screen: the native dialog traps focus and closes on Escape.
  const viewer = useRef<HTMLDialogElement>(null);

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
                loading="lazy"
                onError={(event) => {
                  event.currentTarget.style.visibility = "hidden";
                }}
              />
            </button>
          ))}
        </div>
      )}

      <div className={styles.stage} onPointerDown={onPointerDown} onPointerUp={onPointerUp}>
        {activeImage && !imageFailed ? (
          <>
            <button
              className={cn(styles.zoomButton, zoomed ? styles.zoomOut : styles.zoomIn)}
              type="button"
              aria-label={zoomed ? "Kthe fotografinë në madhësinë normale" : "Zmadho fotografinë e produktit"}
              aria-pressed={zoomed}
              onClick={() => {
                if (swiped.current) { swiped.current = false; return; }
                setZoomed((current) => !current);
              }}
              onKeyDown={onArrowKeys}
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
                alt={altText(activeIndex)}
                fill
                preload
                sizes="(max-width: 768px) 100vw, 50vw"
                onError={() => {
                  setFailedImages((current) => new Set(current).add(activeImage));
                  setZoomed(false);
                }}
              />
            </button>
            <span className={styles.zoomHint} aria-hidden="true">
              {zoomed ? <ZoomOut className={styles.smallIcon} /> : <ZoomIn className={styles.smallIcon} />}
            </span>
            <button type="button" className={styles.fullscreenButton} aria-label="Shiko fotografitë në ekran të plotë"
              onClick={() => { setZoomed(false); viewer.current?.showModal(); }}>
              <Maximize2 className={styles.smallIcon} aria-hidden="true" />
            </button>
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

      {activeImage && (
        <dialog ref={viewer} className={styles.viewer} aria-label={`Fotografitë e ${product.name}`}
          onKeyDown={onArrowKeys} onPointerDown={onPointerDown} onPointerUp={onPointerUp}
          onClick={(event) => { if (event.target === event.currentTarget) viewer.current?.close(); }}>
          <div className={styles.viewerStage}>
            <Image key={`viewer-${activeImage}`} src={activeImage} alt={altText(activeIndex)}
              fill sizes="100vw" className={styles.viewerImage} />
          </div>
          <button type="button" className={styles.viewerClose} aria-label="Mbyll" onClick={() => viewer.current?.close()} autoFocus>
            <X className={styles.navIcon} aria-hidden="true" />
          </button>
          {imageUrls.length > 1 && (
            <>
              <button type="button" className={styles.viewerPrev} aria-label="Fotografia e mëparshme" onClick={() => selectImage(activeIndex - 1)}>
                <ChevronLeft className={styles.navIcon} aria-hidden="true" />
              </button>
              <button type="button" className={styles.viewerNext} aria-label="Fotografia tjetër" onClick={() => selectImage(activeIndex + 1)}>
                <ChevronRight className={styles.navIcon} aria-hidden="true" />
              </button>
              <span className={styles.viewerCounter} aria-live="polite">{activeIndex + 1} / {imageUrls.length}</span>
            </>
          )}
        </dialog>
      )}
    </div>
  );
}
