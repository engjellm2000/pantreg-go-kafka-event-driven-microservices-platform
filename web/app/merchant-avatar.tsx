"use client";

import Image from "next/image";
import { useState } from "react";
import { safeProductImageUrls } from "./product-images";
import styles from "./merchant-avatar.module.css";

export default function MerchantAvatar({
  name,
  imageUrl,
  decorative = false,
}: {
  name: string;
  imageUrl?: string;
  decorative?: boolean;
}) {
  const [failedImageUrl, setFailedImageUrl] = useState<string | null>(null);
  const safeImageUrl = safeProductImageUrls([imageUrl])[0];
  const initials = name.trim().slice(0, 2).toLocaleUpperCase("sq") || "SC";

  return (
    <span className={styles.fallback}>
      {safeImageUrl && failedImageUrl !== safeImageUrl ? (
        <Image
          src={safeImageUrl}
          alt={decorative ? "" : `Fotografia e profilit për ${name}`}
          fill
          className={styles.image}
          sizes="(max-width: 640px) 112px, 144px"
          unoptimized
          onError={() => setFailedImageUrl(safeImageUrl)}
        />
      ) : (
        <span aria-hidden="true">{initials}</span>
      )}
    </span>
  );
}
