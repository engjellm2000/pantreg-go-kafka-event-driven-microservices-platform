"use client";

import { useState } from "react";
import { Share2 } from "@/components/icons";

export default function ShareProduct({ title }: { title: string }) {
  const [status, setStatus] = useState("");

  async function shareProduct() {
    setStatus("");
    try {
      const url = window.location.href;
      if (navigator.share) {
        await navigator.share({ title, url });
        setStatus("Ndarja u përfundua.");
        return;
      }
      if (!navigator.clipboard) throw new Error("Clipboard unavailable");
      await navigator.clipboard.writeText(url);
      setStatus("Lidhja u kopjua.");
    } catch (error) {
      if (error instanceof DOMException && error.name === "AbortError") return;
      setStatus("Lidhja nuk u ndanë. Kopjo adresën nga shfletuesi.");
    }
  }

  return (
    <div className="flex items-center gap-2">
      <button
        className="inline-flex h-12 items-center gap-2 rounded-md border border-line-strong bg-surface px-4 text-[14px] font-semibold text-ink hover:border-ink-soft"
        type="button"
        onClick={() => void shareProduct()}
      >
        <Share2 className="size-[18px]" aria-hidden="true" />
        Ndaj
      </button>
      {status && <span className="text-[12.5px] text-muted" role="status">{status}</span>}
    </div>
  );
}
