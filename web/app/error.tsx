"use client";

import { useEffect } from "react";
import Link from "next/link";

export default function ErrorPage({
  error,
  retry,
}: {
  error: unknown;
  retry: () => void;
}) {
  useEffect(() => {
    console.error("ShopClass route error", error);
  }, [error]);

  return (
    <main className="route-error" role="alert">
      <div>
        <p className="route-error-label">Ndodhi një gabim</p>
        <h1>Faqja nuk u ngarkua.</h1>
        <p>Provo përsëri. Nëse problemi vazhdon, rifresko faqen ose kthehu në faqen kryesore.</p>
        <div className="route-error-actions">
          <button className="button" type="button" onClick={retry}>
            Provo përsëri
          </button>
          <Link className="hero-text-link" href="/">Faqja kryesore</Link>
        </div>
      </div>
    </main>
  );
}
