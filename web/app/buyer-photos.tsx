"use client";

import Image from "next/image";
import { useRef, useState } from "react";
import { ChevronLeft, ChevronRight, X } from "@/components/icons";
import { RatingStars } from "@/components/ui/rating";
import { useProductReviews } from "./product-reviews-data";
import gallery from "./product-gallery.module.css";
import styles from "./buyer-photos.module.css";

export type BuyerPhoto = { url: string; rating: number; body: string };

const reviewPhotoPattern = /^\/media\/reviews\/[A-Za-z0-9_-]{8,64}\.webp$/;

/**
 * Thumbnails of buyers' photos that open a full-screen viewer (the native
 * dialog: focus stays inside, Escape closes it), with the stars and words of
 * the review each photo belongs to.
 */
export function PhotoStrip({ photos, label, size = 72 }: { photos: BuyerPhoto[]; label: string; size?: number }) {
  const viewer = useRef<HTMLDialogElement>(null);
  const [index, setIndex] = useState(0);
  const safe = photos.filter((photo) => reviewPhotoPattern.test(photo.url));
  if (safe.length === 0) return null;
  const active = safe[Math.min(index, safe.length - 1)];
  const step = (by: number) => setIndex((current) => (current + by + safe.length) % safe.length);

  return (
    <>
      <ul className={styles.strip} aria-label={label}>
        {safe.map((photo, photoIndex) => (
          <li key={photo.url}>
            <button type="button" className={styles.thumb} style={{ width: size, height: size }}
              aria-label={`Shiko fotografinë ${photoIndex + 1} nga ${safe.length} të blerësve`}
              onClick={() => { setIndex(photoIndex); viewer.current?.showModal(); }}>
              <Image src={photo.url} alt="" fill sizes={`${size}px`} className={styles.thumbImage} />
            </button>
          </li>
        ))}
      </ul>
      <dialog ref={viewer} className={gallery.viewer} aria-label="Fotot nga blerësit"
        onKeyDown={(event) => {
          if (event.key === "ArrowRight") { event.preventDefault(); step(1); }
          if (event.key === "ArrowLeft") { event.preventDefault(); step(-1); }
        }}
        onClick={(event) => { if (event.target === event.currentTarget) viewer.current?.close(); }}>
        <div className={gallery.viewerStage}>
          <Image key={active.url} src={active.url} alt={`Fotografi nga një blerës: ${active.body.slice(0, 120)}`}
            fill sizes="100vw" className={gallery.viewerImage} />
        </div>
        <div className={styles.caption}>
          <RatingStars value={active.rating} size={14} />
          <p>{active.body}</p>
        </div>
        <button type="button" className={gallery.viewerClose} aria-label="Mbyll" onClick={() => viewer.current?.close()} autoFocus>
          <X className={gallery.navIcon} aria-hidden="true" />
        </button>
        {safe.length > 1 && (
          <>
            <button type="button" className={gallery.viewerPrev} aria-label="Fotografia e mëparshme" onClick={() => step(-1)}>
              <ChevronLeft className={gallery.navIcon} aria-hidden="true" />
            </button>
            <button type="button" className={gallery.viewerNext} aria-label="Fotografia tjetër" onClick={() => step(1)}>
              <ChevronRight className={gallery.navIcon} aria-hidden="true" />
            </button>
            <span className={gallery.viewerCounter} aria-live="polite">{Math.min(index, safe.length - 1) + 1} / {safe.length}</span>
          </>
        )}
      </dialog>
    </>
  );
}

/** Under the product photos: every photo from approved reviews, newest first. */
export default function BuyerPhotos({ productId }: { productId: string }) {
  const { reviews } = useProductReviews(productId);
  const photos = reviews.flatMap((review) =>
    (review.photos ?? []).map((url) => ({ url, rating: review.rating, body: review.body })));
  if (photos.length === 0) return null;
  return (
    <section className={styles.section} aria-labelledby="buyer-photos-title">
      <h2 id="buyer-photos-title" className={styles.title}>
        Fotot nga blerësit <span className={styles.count}>({photos.length})</span>
      </h2>
      <PhotoStrip photos={photos} label="Fotot nga blerësit" />
    </section>
  );
}
