"use client";

import Image from "next/image";
import { useEffect, useRef, useState } from "react";
import { ChevronLeft, ChevronRight, ImageOff, Upload, X } from "@/components/icons";
import { safeProductImageUrls } from "../product-images";
import styles from "./listing-photos.module.css";

export const MAX_LISTING_PHOTOS = 12;
const ACCEPT = "image/jpeg,image/png,image/webp";

type Upload = { name: string; state: "uploading" | "error"; error?: string };

/**
 * A listing's photos: upload from the device (several at once), add by
 * address, reorder (the first is the main photo, shown on cards) and remove.
 * Uploads are checked, turned upright, stripped of their metadata and saved
 * as WebP by /api/seller/media before they appear here.
 */
export const MAX_PHOTO_DESCRIPTION = 150;

export default function ListingPhotos({ photos, onChange, alts = {}, onAltChange, disabled = false }: {
  photos: string[];
  onChange: (photos: string[]) => void;
  /** Description (alt text) of each photo, by address. */
  alts?: Record<string, string>;
  onAltChange?: (photo: string, alt: string) => void;
  disabled?: boolean;
}) {
  const [uploads, setUploads] = useState<Upload[]>([]);
  const [address, setAddress] = useState("");
  const [addressError, setAddressError] = useState("");
  const [broken, setBroken] = useState<Set<string>>(() => new Set());
  const fileInput = useRef<HTMLInputElement>(null);
  // Uploads finish one after another; always add to the newest list.
  const latest = useRef(photos);
  useEffect(() => { latest.current = photos; }, [photos]);

  const room = MAX_LISTING_PHOTOS - photos.length - uploads.filter((upload) => upload.state === "uploading").length;

  async function upload(files: FileList | null) {
    if (!files?.length) return;
    const chosen = [...files].slice(0, Math.max(0, room));
    const skipped = files.length - chosen.length;
    setUploads((current) => [
      ...current.filter((item) => item.state === "uploading"),
      ...chosen.map((file) => ({ name: file.name, state: "uploading" as const })),
      ...(skipped > 0 ? [{ name: `${skipped} fotografi`, state: "error" as const, error: `Lejohen deri në ${MAX_LISTING_PHOTOS} fotografi për produkt.` }] : []),
    ]);
    for (const file of chosen) {
      const body = new FormData();
      body.set("photo", file);
      let next: Upload | null;
      try {
        const response = await fetch("/api/seller/media", { method: "POST", body });
        const result = await response.json().catch(() => ({})) as { url?: string; error?: string };
        if (response.ok && result.url) {
          latest.current = [...latest.current, result.url];
          onChange(latest.current);
          next = null;
        } else {
          next = { name: file.name, state: "error", error: result.error ?? "Fotografia nuk u ngarkua." };
        }
      } catch {
        next = { name: file.name, state: "error", error: "Lidhja dështoi. Provo përsëri." };
      }
      setUploads((current) => {
        const index = current.findIndex((item) => item.name === file.name && item.state === "uploading");
        const copy = [...current];
        if (index >= 0) copy.splice(index, 1, ...(next ? [next] : []));
        return copy;
      });
    }
    if (fileInput.current) fileInput.current.value = "";
  }

  function addAddress() {
    const value = address.trim();
    if (!value) return;
    if (safeProductImageUrls([value]).length !== 1) {
      setAddressError("Përdor një adresë të plotë HTTPS të fotografisë.");
      return;
    }
    if (photos.includes(value)) {
      setAddressError("Kjo fotografi është shtuar tashmë.");
      return;
    }
    if (photos.length >= MAX_LISTING_PHOTOS) {
      setAddressError(`Lejohen deri në ${MAX_LISTING_PHOTOS} fotografi për produkt.`);
      return;
    }
    onChange([...photos, value]);
    setAddress("");
    setAddressError("");
  }

  function move(index: number, by: number) {
    const target = index + by;
    if (target < 0 || target >= photos.length) return;
    const copy = [...photos];
    [copy[index], copy[target]] = [copy[target], copy[index]];
    onChange(copy);
  }

  return (
    <div className={styles.photos}>
      <div className={styles.header}>
        <span className={styles.title}>Fotografitë</span>
        <span className={styles.count}>{photos.length} / {MAX_LISTING_PHOTOS}</span>
      </div>
      <p className={styles.help} id="listing-photos-help">
        JPEG, PNG ose WebP deri në 10 MB, të paktën 300×300 piksel. E para është fotografia kryesore. Vendndodhja dhe të dhënat e kamerës hiqen automatikisht.
      </p>
      {onAltChange && photos.length > 0 && (
        <p className={styles.help} id="listing-photos-alt-help">
          Përshkruaj shkurt çfarë tregon secila fotografi (p.sh. „Ora nga pas, rripi i zi“). E lexojnë blerësit me lexues ekrani dhe e përdor Google për kërkimin e imazheve. Pa përshkrim, përdoret emri i produktit.
        </p>
      )}

      {photos.length > 0 && (
        <ol className={styles.grid} aria-label="Fotografitë e produktit">
          {photos.map((photo, index) => (
            <li key={photo} className={styles.item}>
              <div className={styles.thumb}>
                {broken.has(photo) ? (
                  <ImageOff className={styles.brokenIcon} aria-hidden="true" />
                ) : (
                  <Image src={photo} alt={`Fotografia ${index + 1}`} fill sizes="128px" className={styles.image}
                    onError={() => setBroken((current) => new Set(current).add(photo))} />
                )}
                {index === 0 && <span className={styles.main}>Kryesore</span>}
              </div>
              {broken.has(photo) && <span className={styles.itemError}>Nuk hapet</span>}
              {onAltChange && (
                <input type="text" className={styles.alt} value={alts[photo] ?? ""} maxLength={MAX_PHOTO_DESCRIPTION} disabled={disabled}
                  placeholder="Çfarë tregon?" aria-label={`Përshkrimi i fotografisë ${index + 1}`} aria-describedby="listing-photos-alt-help"
                  onChange={(event) => onAltChange(photo, event.currentTarget.value)} />
              )}
              <div className={styles.actions}>
                <button type="button" className={styles.iconButton} onClick={() => move(index, -1)} disabled={disabled || index === 0}
                  aria-label={`Lëviz fotografinë ${index + 1} majtas`}>
                  <ChevronLeft aria-hidden="true" />
                </button>
                <button type="button" className={styles.iconButton} onClick={() => move(index, 1)} disabled={disabled || index === photos.length - 1}
                  aria-label={`Lëviz fotografinë ${index + 1} djathtas`}>
                  <ChevronRight aria-hidden="true" />
                </button>
                <button type="button" className={styles.iconButton} onClick={() => onChange(photos.filter((item) => item !== photo))} disabled={disabled}
                  aria-label={`Hiq fotografinë ${index + 1}`}>
                  <X aria-hidden="true" />
                </button>
              </div>
            </li>
          ))}
        </ol>
      )}

      {uploads.length > 0 && (
        <ul className={styles.uploads} aria-live="polite">
          {uploads.map((item, index) => (
            <li key={`${item.name}-${index}`} className={item.state === "error" ? styles.uploadError : styles.uploading}>
              {item.state === "uploading" ? `Po ngarkohet ${item.name}…` : `${item.name}: ${item.error}`}
            </li>
          ))}
        </ul>
      )}

      <div className={styles.controls}>
        <label className={styles.uploadButton} aria-disabled={disabled || room <= 0}>
          <Upload className={styles.uploadIcon} aria-hidden="true" />
          Ngarko fotografi
          <input ref={fileInput} type="file" accept={ACCEPT} multiple className="sr-only" disabled={disabled || room <= 0}
            aria-describedby="listing-photos-help" onChange={(event) => void upload(event.currentTarget.files)} />
        </label>
        <div className={styles.addressRow}>
          <input type="url" inputMode="url" placeholder="ose ngjit adresën https://…" value={address} disabled={disabled}
            aria-label="Adresa e një fotografie" onChange={(event) => { setAddress(event.currentTarget.value); setAddressError(""); }}
            onKeyDown={(event) => { if (event.key === "Enter") { event.preventDefault(); addAddress(); } }} />
          <button type="button" className="button button-secondary" onClick={addAddress} disabled={disabled}>Shto</button>
        </div>
        {addressError && <p className={styles.uploadError} role="alert">{addressError}</p>}
      </div>
    </div>
  );
}
