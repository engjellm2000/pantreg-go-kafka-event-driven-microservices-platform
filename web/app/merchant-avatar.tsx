"use client";

import Image from "next/image";
import { useState } from "react";
import { safeProductImageUrls } from "./product-images";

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
    <span className="absolute inset-0 grid place-items-center bg-brand-50 text-[15px] font-bold text-brand-800">
      {safeImageUrl && failedImageUrl !== safeImageUrl ? (
        <Image
          src={safeImageUrl}
          alt={decorative ? "" : `Fotografia e profilit për ${name}`}
          fill
          className="object-cover"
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
