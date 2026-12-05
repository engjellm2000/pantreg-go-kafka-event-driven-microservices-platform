"use client";

import { useEffect, useState } from "react";

let request: Promise<boolean> | null = null;

/** The browser-side twin of loadCardPayments(), for client pages (the cart). */
export function useCardPayments(): boolean {
  const [available, setAvailable] = useState(false);
  useEffect(() => {
    let active = true;
    request ??= fetch("/api/payments/providers", { cache: "no-store" })
      .then(async (response) => response.ok && (await response.json() as { raiffeisen?: unknown }).raiffeisen === true)
      .catch(() => false);
    void request.then((value) => { if (active) setAvailable(value); });
    return () => { active = false; };
  }, []);
  return available;
}
