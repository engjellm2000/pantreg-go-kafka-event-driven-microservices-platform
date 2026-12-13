import type { Metadata } from "next";
import Link from "next/link";
import { sellerTerms } from "../business";
import { STANDARD_DELIVERY_FEE_MINOR } from "../delivery";
import { formatPrice } from "../format-price";
import LegalPage, { type LegalSection } from "../legal/legal-page";

export const metadata: Metadata = {
  title: "Kushtet për shitësit",
  description: `Si shet një dyqan në Pantreg: miratimi, shqyrtimi i produkteve, komisioni ${sellerTerms.commissionPercent}%, pagesa e fitimeve pas ${sellerTerms.payoutHoldDays} ditësh dhe pezullimi.`,
  alternates: { canonical: "/kushtet-per-shitesit" },
};

// The figures come from business.json; business.test.mts checks them against
// the commissions and settlements services.
export default function SellerTermsPage() {
  const fee = formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR");
  const sections: LegalSection[] = [
    {
      id: "miratimi",
      title: "Aplikimi dhe miratimi",
      body: (
        <p>
          Apliko te <Link href="/seller">Bëhu shitës</Link> me emrin e dyqanit, të dhënat e biznesit dhe kontaktin, dhe
          prano këto kushte. Ekipi ynë e shqyrton aplikimin; statusin e sheh te paneli i shitësit. Mund të shesësh vetëm
          pasi dyqani miratohet.
        </p>
      ),
    },
    {
      id: "produktet",
      title: "Produktet",
      body: (
        <p>
          Çdo produkt që shton shqyrtohet nga ekipi ynë para se të shfaqet në faqe. Je përgjegjës që emri, përshkrimi,
          fotot, çmimi dhe stoku të jenë të sakta, dhe që produktin ke të drejtë ta shesësh. Çmimet përfshijnë TVSH-në.
          Për çdo produkt mund të caktosh edhe kohën e dërgesës në ditë pune.
        </p>
      ),
    },
    {
      id: "porosite",
      title: "Porositë dhe dërgesa",
      body: (
        <>
          <p>
            Porositë e tua shfaqen te paneli i shitësit. Paketo artikujt, nise pakon me korrier dhe shëno korrierin dhe
            numrin e gjurmimit, që klienti ta ndjekë pakon.
          </p>
          <p>
            Klienti paguan {fee} dërgesë për çdo dyqan. Kjo shumë të kalon ty e plotë, pa komision. Fatura për artikujt e
            tu dhe për dërgesën e tyre lëshohet në emër të dyqanit tënd.
          </p>
        </>
      ),
    },
    {
      id: "komisioni",
      title: "Komisioni",
      body: (
        <p>
          Për çdo shitje Pantreg mban <strong>{sellerTerms.commissionPercent}%</strong> të vlerës së artikujve, me TVSH
          të përfshirë. Për dërgesën nuk mbajmë komision. Fitimet e tua i sheh te paneli i shitësit.
        </p>
      ),
    },
    {
      id: "pagesat",
      title: "Fitimet dhe pagesat",
      body: (
        <>
          <p>
            Fitimi nga çdo shitje mbetet në pritje <strong>{sellerTerms.payoutHoldDays} ditë</strong> pasi porosia
            paguhet; te pagesa në dorëzim, kjo ndodh kur klienti e paguan korrierin. Kjo mbulon afatin e kthimit. Pastaj
            fitimi kalon në balancën që mund të të paguhet.
          </p>
          <p>
            Pagesat i bëjmë me transfertë bankare në IBAN-in që ke ruajtur te paneli i shitësit. Çdo pagesë shfaqet atje
            me shumën, datën dhe referencën e bankës. Kur IBAN-i ndryshon, të dërgojmë email, që të na lajmërosh
            menjëherë nëse ndryshimin nuk e ke bërë ti.
          </p>
        </>
      ),
    },
    {
      id: "rimbursimet",
      title: "Kthimet dhe rimbursimet",
      body: (
        <p>
          Kur rimbursohet një porosi e jotja, shuma që të takonte për të zbritet nga fitimet e tua: së pari nga fitimet
          në pritje, pastaj nga balanca. Nëse balanca del negative, pagesat ndalen derisa ajo të mbulohet nga shitjet e
          ardhshme. Rregullat e kthimit për blerësit janë te <Link href="/kthimet">Kthimet dhe rimbursimet</Link>.
        </p>
      ),
    },
    {
      id: "pezullimi",
      title: "Pezullimi",
      body: (
        <p>
          Mund ta pezullojmë një dyqan kur shkel këto kushte, për shembull me produkte të pasakta ose me porosi që nuk
          nisen. Gjatë pezullimit produktet e dyqanit nuk shfaqen në faqe. Kur pezullimi hiqet, produktet rishfaqen siç
          ishin.
        </p>
      ),
    },
    {
      id: "ndryshimet",
      title: "Ndryshimet e kushteve",
      body: (
        <p>
          Kur këto kushte ndryshojnë, ndryshon edhe data në krye të faqes, dhe paneli i shitësit të kërkon t&apos;i
          pranosh. Deri atëherë nuk mund të dërgosh produkte të reja për shqyrtim.
        </p>
      ),
    },
  ];

  return (
    <LegalPage
      title="Kushtet për shitësit"
      updated={sellerTerms.version}
      intro={
        <p>
          Këto kushte vlejnë për çdo dyqan që shet në Pantreg. I pranon kur aplikon dhe, sa herë që ndryshojnë, nga
          paneli i shitësit. Për blerësit vlejnë <Link href="/kushtet">Kushtet e përdorimit</Link>.
        </p>
      }
      sections={sections}
    />
  );
}
