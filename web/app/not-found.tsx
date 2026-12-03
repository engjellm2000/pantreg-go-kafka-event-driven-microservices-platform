import { SearchX } from "@/components/icons";
import { ButtonLink } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/primitives";

export default function NotFound() {
  return (
    <main className="container-page py-10 sm:py-16">
      <div className="mx-auto max-w-xl rounded-xl border border-line bg-surface">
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
