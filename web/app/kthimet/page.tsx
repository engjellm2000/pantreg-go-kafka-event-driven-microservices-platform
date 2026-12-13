import type { Metadata } from "next";
import Link from "next/link";
import { loadCardPayments } from "../card-payments";
import LegalPage, { Pending, type LegalSection } from "../legal/legal-page";
import { returnWindowDays } from "../return-requests";

export const metadata: Metadata = {
  title: "Kthimet dhe rimbursimet",
  description: `Si ta kthesh një produkt brenda ${returnWindowDays} ditëve nga dorëzimi dhe si të kthehen paratë.`,
  alternates: { canonical: "/kthimet" },
};

export default async function ReturnsPage() {
  const cardPayments = await loadCardPayments();
  const sections: LegalSection[] = [
    {
      id: "afati",
      title: "Afati",
      body: (
        <p>
          Ke {returnWindowDays} ditë nga dita kur porosia u dorëzua për ta kërkuar kthimin. Nëse porosia erdhi në disa
          pako, afati llogaritet nga pakoja e fundit. Data deri kur mund ta kërkosh shfaqet te porosia; pas saj kërkesa
          nuk pranohet më.
        </p>
      ),
    },
    {
      id: "si-ta-kerkosh",
      title: "Si ta kërkosh",
      body: (
        <>
          <ul>
            <li><strong>Me llogari:</strong> hap porosinë te <Link href="/account">Llogaria ime</Link> dhe zgjidh “Kërko kthim”.</li>
            <li><strong>Pa llogari:</strong> hap lidhjen te emaili i porosisë; aty gjen të njëjtin formular.</li>
          </ul>
          <p>
            Zgjidh arsyen dhe, nëse do, shkruaj çfarë ndodhi. Nëse ke paguar në dorëzim, shkruaj edhe IBAN-in dhe emrin
            e mbajtësit të llogarisë ku do të t&apos;i kthejmë paratë. Të dërgojmë email kur e marrim kërkesën.
          </p>
        </>
      ),
    },
    {
      id: "shqyrtimi",
      title: "Shqyrtimi dhe gjendja e produktit",
      body: (
        <>
          <p>
            Ekipi ynë e shqyrton kërkesën dhe të njofton me email nëse u miratua; nëse refuzohet, në email shkruhet
            arsyeja. Kërkesa vetë nuk e nis rimbursimin.
          </p>
          <p>
            Ktheje produktin me të gjitha pjesët, aksesorët dhe dokumentet që erdhën me të. E kontrollojmë kur mbërrin
            te ne dhe të njoftojmë me email.
          </p>
        </>
      ),
    },
    {
      id: "dergimi",
      title: "Dërgimi i produktit",
      body: (
        <p>
          Pasi kërkesa miratohet, dërgoje produktin sipas udhëzimeve në email. Kush e paguan dërgesën e kthimit: <Pending />
        </p>
      ),
    },
    {
      id: "rimbursimi",
      title: "Rimbursimi",
      body: (
        <>
          <ul>
            {cardPayments && <li><strong>Kartë:</strong> paratë kthehen në të njëjtën kartë.</li>}
            <li><strong>Pagesë në dorëzim:</strong> paratë i dërgojmë me transfertë bankare në IBAN-in që shkruan te kërkesa.</li>
          </ul>
          <p>
            Rimbursimin e bëjmë pasi produkti mbërrin te ne dhe kontrollohet, dhe të dërgojmë email kur kryhet. Sa
            shpejt paguhet pasi produkti mbërrin: <Pending />
          </p>
        </>
      ),
    },
    {
      id: "perjashtimet",
      title: "Produktet që nuk kthehen",
      body: <p>Lista e produkteve që nuk mund të kthehen: <Pending /></p>,
    },
  ];

  return (
    <LegalPage
      title="Kthimet dhe rimbursimet"
      updated="2026-12-12"
      intro={
        <p>
          Mund ta kthesh një produkt brenda {returnWindowDays} ditëve nga dorëzimi. Këtu shpjegojmë si ta kërkosh
          kthimin, çfarë ndodh pastaj dhe si të kthehen paratë.
        </p>
      }
      sections={sections}
    />
  );
}
