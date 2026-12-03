"use client";

import { useEffect } from "react";
import { AlertTriangle } from "@/components/icons";
import { Button, ButtonLink } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/primitives";
import styles from "./error.module.css";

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
    <main className={`${styles.page} container-page`} role="alert">
      <div className={styles.box}>
        <EmptyState
          as="h1"
          icon={<AlertTriangle aria-hidden="true" />}
          title="Faqja nuk u ngarkua"
          description="Provo përsëri. Nëse problemi vazhdon, rifresko faqen ose kthehu në faqen kryesore."
          action={
            <>
              <Button variant="primary" onClick={retry}>Provo përsëri</Button>
              <ButtonLink href="/" variant="secondary">Faqja kryesore</ButtonLink>
            </>
          }
        />
      </div>
    </main>
  );
}
