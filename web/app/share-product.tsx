"use client";

import { useState } from "react";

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
    <div className="share-product">
      <button className="text-button" type="button" onClick={() => void shareProduct()}>
        Ndaj produktin
      </button>
      {status && <span role="status">{status}</span>}
    </div>
  );
}
