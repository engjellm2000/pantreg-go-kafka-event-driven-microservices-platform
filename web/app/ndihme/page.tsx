import type { Metadata } from "next";
import Link from "next/link";
import { sellerTerms } from "../business";
import { loadCardPayments } from "../card-payments";
import { STANDARD_DELIVERY_FEE_MINOR } from "../delivery";
import { DEFAULT_DELIVERY_DAYS } from "../delivery-estimate";
import { formatPrice } from "../format-price";
import LegalPage, { type LegalSection } from "../legal/legal-page";
import { returnWindowDays } from "../return-requests";

export const metadata: Metadata = {
  title: "Qendra e ndihmës",
  description: "Përgjigje të shkurtra për porosinë, pagesën, dërgesën, gjurmimin, anulimin, kthimet, llogarinë dhe shitjen në Pantreg.",
  alternates: { canonical: "/ndihme" },
};

function More({ href, children }: { href: string; children: string }) {
  return <p><Link href={href}>{children}</Link> <span aria-hidden="true">→</span></p>;
}

export default async function HelpPage() {
  const cardPayments = await loadCardPayments();
  const fee = formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR");
  const sections: LegalSection[] = [
    {
      id: "porosia",
      title: "Si të porosis?",
      body: (
        <>
          <p>
            Shto produktet në shportë dhe vazhdo te arka. Mund të porositësh edhe pa llogari. Pas porosisë të vjen një
            email me konfirmimin dhe një lidhje për ta ndjekur porosinë.
          </p>
          <More href="/cart">Shko te shporta</More>
        </>
      ),
    },
    {
      id: "pagesa",
      title: "Si paguaj?",
      body: (
        <>
          <p>
            {cardPayments
              ? "Me para në dorë kur vjen pakoja, ose me kartë në faqen e sigurt të Raiffeisen Bank Kosovo."
              : "Me para në dorë, kur korrieri ta sjell pakon."}
          </p>
          <More href="/kushtet#pagesa">Më shumë për pagesën</More>
        </>
      ),
    },
    {
      id: "dergesa",
      title: "Sa kushton dhe sa zgjat dërgesa?",
      body: (
        <>
          <p>
            {fee} për çdo dyqan nga i cili blen. Koha e dërgesës shfaqet te çdo produkt në ditë pune, zakonisht{" "}
            {DEFAULT_DELIVERY_DAYS.min}–{DEFAULT_DELIVERY_DAYS.max} ditë. Dërgojmë vetëm në Kosovë.
          </p>
          <More href="/kushtet#dergesa">Më shumë për dërgesën</More>
        </>
      ),
    },
    {
      id: "gjurmimi",
      title: "Ku është porosia ime?",
      body: (
        <>
          <p>
            Me llogari, hape porosinë te <Link href="/account">Llogaria ime</Link>. Pa llogari, hap lidhjen te emaili i
            porosisë, ose përdor faqen Gjurmo porosinë me referencën dhe çelësin e porosisë. Pasi pakoja niset, aty
            shfaqet edhe numri i gjurmimit.
          </p>
          <More href="/orders/track">Gjurmo porosinë</More>
        </>
      ),
    },
    {
      id: "anulimi",
      title: "Si ta anuloj porosinë?",
      body: (
        <>
          <p>
            Me llogari, te Llogaria ime, me butonin “Anulo porosinë”, derisa porosia nuk është konfirmuar ende. Pas
            konfirmimit nuk anulohet më, por mund ta kthesh produktin pasi ta marrësh.
          </p>
          <More href="/kushtet#anulimi">Më shumë për anulimin</More>
        </>
      ),
    },
    {
      id: "kthimet",
      title: "Si ta kthej një produkt?",
      body: (
        <>
          <p>
            Brenda {returnWindowDays} ditëve nga dorëzimi, nga faqja e porosisë te Llogaria ime ose nga lidhja te emaili
            i porosisë. Rimbursimi bëhet pasi produkti mbërrin te ne dhe kontrollohet.
          </p>
          <More href="/kthimet">Kthimet dhe rimbursimet</More>
        </>
      ),
    },
    {
      id: "llogaria",
      title: "Llogaria dhe fjalëkalimi",
      body: (
        <>
          <p>
            Te Llogaria ime ndryshon të dhënat, adresat dhe fjalëkalimin, dhe mund t&apos;i shkarkosh të dhënat ose ta
            fshish llogarinë. Nëse e ke harruar fjalëkalimin, mund ta rivendosësh me email.
          </p>
          <More href="/forgot-password">Rivendos fjalëkalimin</More>
        </>
      ),
    },
    {
      id: "shitja",
      title: "Si të shes në Pantreg?",
      body: (
        <>
          <p>
            Apliko me të dhënat e biznesit. Pasi dyqani miratohet, shton produkte, të cilat shqyrtohen para se të
            shfaqen. Komisioni është {sellerTerms.commissionPercent}% i vlerës së artikujve, dhe fitimet mund të paguhen{" "}
            {sellerTerms.payoutHoldDays} ditë pasi porosia paguhet.
          </p>
          <p>
            <Link href="/seller">Bëhu shitës</Link> <span aria-hidden="true">→</span>
            {" · "}
            <Link href="/kushtet-per-shitesit">Kushtet për shitësit</Link> <span aria-hidden="true">→</span>
          </p>
        </>
      ),
    },
  ];

  return (
    <LegalPage
      title="Qendra e ndihmës"
      updated="2026-12-12"
      intro={
        <p>
          Përgjigje të shkurtra për pyetjet më të shpeshta. Nëse nuk e gjen atë që kërkon,{" "}
          <Link href="/kontakt">na kontakto</Link>.
        </p>
      }
      sections={sections}
    />
  );
}
