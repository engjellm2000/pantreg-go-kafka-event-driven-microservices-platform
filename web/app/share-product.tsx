"use client";

import { useState } from "react";
import { Share2 } from "@/components/icons";
import styles from "./share-product.module.css";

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
    <div className={styles.share}>
      <button
        className={styles.button}
        type="button"
        onClick={() => void shareProduct()}
      >
        <Share2 className={styles.icon} aria-hidden="true" />
        Ndaj
      </button>
      {status && <span className={styles.status} role="status">{status}</span>}
    </div>
  );
}
