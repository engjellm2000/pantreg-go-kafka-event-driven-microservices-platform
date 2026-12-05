import { SearchX } from "@/components/icons";
import { ButtonLink } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/primitives";
import styles from "./not-found.module.css";
import type { Metadata } from "next";

export const metadata: Metadata = { title: "Faqja nuk u gjet" };

export default function NotFound() {
  return (
    <main className={`${styles.page} container-page`}>
      <div className={styles.box}>
        <EmptyState
          as="h1"
          icon={<SearchX aria-hidden="true" />}
          title="Faqja nuk u gjet"
          description="Lidhja mund të mos jetë më e vlefshme. Kthehu në faqen kryesore ose kërko një produkt."
          action={
            <>
              <ButtonLink href="/" variant="primary">Faqja kryesore</ButtonLink>
              <ButtonLink href="/search" variant="secondary">Kërko produkte</ButtonLink>
            </>
          }
        />
      </div>
    </main>
  );
}
