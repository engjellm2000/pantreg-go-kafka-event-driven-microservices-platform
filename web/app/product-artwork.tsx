import { getImageProps } from "next/image";
import { ImageOff } from "@/components/icons";
import type { StoreProduct } from "./cart-provider";
import { safeProductImageUrls } from "./product-images";
import styles from "./product-artwork.module.css";

/**
 * Product image on a white tile (object-contain, so packshots are never cropped).
 * Callers size the wrapper; this fills it.
 *
 * Plain HTML, not a client component: a page of product cards needs no React
 * work to show its images. The placeholder sits underneath; when an image
 * fails to load, the page-wide listener in imageFailureScript marks it and CSS
 * hides it, uncovering the placeholder.
 */
export default function ProductArtwork({
  product,
  large = false,
  illustrativeOnly = false,
  eager = false,
}: {
  product: StoreProduct;
  large?: boolean;
  illustrativeOnly?: boolean;
  /** First cards of a results grid: fetched right away, ahead of other images. */
  eager?: boolean;
}) {
  const imageUrl = illustrativeOnly ? undefined : safeProductImageUrls(product.imageUrls)[0];
  const image = imageUrl ? getImageProps({
    src: imageUrl,
    alt: "",
    fill: true,
    sizes: large ? "(max-width: 640px) 100vw, 55vw" : "(max-width: 640px) 48vw, 280px",
    loading: eager ? "eager" : "lazy",
    fetchPriority: eager ? "high" : undefined,
  }).props : null;

  return (
    <div className={styles.artwork} aria-hidden="true">
      <div className={styles.placeholder}>
        <ImageOff className={large ? styles.placeholderIconLarge : styles.placeholderIconSmall} strokeWidth={1.5} />
        {large && <span className={styles.placeholderText}>Pa fotografi</span>}
      </div>
      {image && (
        // eslint-disable-next-line @next/next/no-img-element -- getImageProps gives the optimized srcset
        <img {...image} alt="" data-artwork="" className={large ? styles.imageLarge : styles.imageSmall} />
      )}
    </div>
  );
}

/**
 * Inline script for the root layout: one capture listener that marks failed
 * product images (data-failed), so ProductArtwork needs no per-image handler.
 * It runs before any image can fail; error events don't bubble, hence capture.
 */
export const imageFailureScript =
  `document.addEventListener("error",function(e){var t=e.target;if(t&&t.tagName==="IMG"&&t.hasAttribute("data-artwork"))t.setAttribute("data-failed","")},true);`;
