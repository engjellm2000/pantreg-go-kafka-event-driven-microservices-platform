import type { Metadata } from "next";
import Link from "next/link";
import { business } from "../business";
import { loadCardPayments } from "../card-payments";
import LegalPage, { type LegalSection } from "../legal/legal-page";

export const metadata: Metadata = {
  title: "Privatësia dhe cookies",
  description: "Cilat të dhëna personale mbledh Pantreg, pse, kujt ua jep, sa kohë i mban dhe si mund t'i shkarkosh ose t'i fshish.",
  alternates: { canonical: "/privatesia" },
};

export default async function PrivacyPage() {
  const cardPayments = await loadCardPayments();
  const sections: LegalSection[] = [
    {
      id: "te-dhenat",
      title: "Çfarë mbledhim dhe pse",
      body: (
        <>
          <ul>
            <li>
              <strong>Llogaria:</strong> emri, emaili dhe fjalëkalimi, të cilin e ruajmë vetëm të koduar, që askush të
              mos e lexojë. Nëse i shton vetë, edhe telefoni, datëlindja dhe gjinia. I përdorim që të hysh në llogari dhe
              që ta plotësojmë arkën më shpejt.
            </li>
            <li><strong>Adresat</strong> e dorëzimit që ruan në llogari.</li>
            <li>
              <strong>Porositë:</strong> çfarë ke blerë, emri, telefoni dhe adresa e dorëzimit, mënyra e pagesës dhe
              faturat. Na duhen për ta dërguar porosinë, për kthimet dhe sepse ligji tatimor kërkon që faturat të ruhen.
            </li>
            <li>
              <strong>Rimbursimet:</strong> kur kërkon kthimin e një porosie të paguar në dorëzim, IBAN-i dhe emri i
              mbajtësit të llogarisë, vetëm që të t&apos;i kthejmë paratë. Ekipi i ndihmës sheh vetëm katër shifrat e fundit
              të IBAN-it; IBAN-in e plotë e sheh vetëm stafi që bën rimbursimet.
            </li>
            <li>
              <strong>Vlerësimet</strong> dhe fotot që ngarkon. Shfletuesi yt i heq fotos vendndodhjen dhe metadatat e
              tjera para se ta dërgojë.
            </li>
            <li>
              <strong>Dyqanet partnere:</strong> të dhënat e biznesit dhe të kontaktit, si dhe llogaria bankare ku marrin
              pagesat.
            </li>
          </ul>
          <p>
            Numërojmë shikimet e produkteve dhe shtimet në shportë, që t&apos;u tregojmë shitësve statistikat e tyre. Këto
            numërime nuk përmbajnë asgjë që të identifikon.
          </p>
        </>
      ),
    },
    {
      id: "marresit",
      title: "Kujt ua japim",
      body: (
        <>
          <ul>
            <li>
              <strong>Dyqanit që të shet</strong> artikullin: emrin, telefonin dhe adresën e dorëzimit, që ta nisë pakon.
            </li>
            <li><strong>Korrierit</strong> që e sjell pakon, përmes dyqanit: emrin, telefonin dhe adresën.</li>
            {cardPayments && (
              <li>
                <strong>Raiffeisen Bank Kosovo</strong>, kur paguan me kartë: emrin, emailin, telefonin, adresën dhe
                shumën e porosisë, që banka ta kryejë dhe ta verifikojë pagesën. Të dhënat e kartës i shkruan vetëm në
                faqen e bankës.
              </li>
            )}
            <li><strong>Ofruesit të emailit</strong> që dërgon emailet tona për porositë, kthimet dhe llogarinë.</li>
            <li>
              <strong>Google Cloud</strong>, ku funksionon Pantreg dhe ruhen të dhënat, në qendrën e të dhënave në
              Frankfurt, Gjermani.
            </li>
            <li>
              <strong>Google, Apple ose Facebook</strong>, vetëm nëse zgjedh të hysh përmes tyre: ata e dinë që ke hyrë
              në Pantreg dhe na japin emrin dhe emailin tënd.
            </li>
          </ul>
          <p>Nuk i shesim të dhënat e tua dhe nuk ua japim të tjerëve për reklama.</p>
        </>
      ),
    },
    {
      id: "ruajtja",
      title: "Sa kohë i mbajmë",
      body: (
        <ul>
          <li>Llogarinë dhe adresat, derisa ta fshish llogarinë.</li>
          <li>
            Porositë, faturat dhe rimbursimet, bashkë me IBAN-in e rimbursimit, i mbajmë edhe pas fshirjes së llogarisë,
            sepse ligji tatimor kërkon ruajtjen e tyre. Pas fshirjes ato nuk lidhen më me një llogari që mund të përdoret.
          </li>
          <li>
            Vlerësimet dhe fotot e publikuara mbeten te produkti edhe pas fshirjes së llogarisë. Nëse do që të hiqet
            një vlerësim yti, na shkruaj.
          </li>
          <li>Seancat e hyrjes skadojnë vetë dhe fshihen 30 ditë pas skadimit.</li>
        </ul>
      ),
    },
    {
      id: "te-drejtat",
      title: "Të drejtat e tua",
      body: (
        <>
          <p>
            Te <Link href="/account">Llogaria ime</Link> mund t&apos;i shohësh dhe t&apos;i ndryshosh të dhënat dhe adresat,
            dhe t&apos;i shkarkosh faturat. Te pjesa “Siguria dhe privatësia” mund t&apos;i shkarkosh të dhënat personale që
            ruajmë për llogarinë (“Shkarko të dhënat”, në format JSON) dhe ta fshish llogarinë (“Fshi llogarinë”).
          </p>
          <p>
            Për çdo kërkesë tjetër, për shembull që të korrigjojmë diçka që nuk mund ta ndryshosh vetë, na shkruaj te{" "}
            <a href={`mailto:${business.supportEmail}`}>{business.supportEmail}</a>.
          </p>
          <p>
            Nëse mendon se i kemi trajtuar gabim të dhënat e tua, mund të ankohesh te Agjencia për Informim dhe
            Privatësi e Kosovës.
          </p>
        </>
      ),
    },
    {
      id: "cookies",
      title: "Cookies dhe ruajtja në shfletues",
      body: (
        <ul>
          <li>
            Përdorim vetëm cookie-t që duhen për hyrjen: një cookie seance kur hyn në llogari, dhe një cookie që zgjat 10
            minuta gjatë hyrjes me Google, Apple ose Facebook.
          </li>
          <li>
            Shporta, të ruajturat dhe produktet që ke parë së fundi ruhen në këtë shfletues. Kur hyn në llogari, shporta
            dhe të ruajturat ruhen edhe te llogaria, që t&apos;i gjesh në çdo pajisje dhe që të të njoftojmë me email për
            to, sipas zgjedhjeve të tua te llogaria.
          </li>
          <li>
            Nëse në arkë zgjedh që t&apos;i mbajmë mend të dhënat, emri, kontakti dhe adresa ruhen vetëm në këtë shfletues.
            Mund ta heqësh zgjedhjen në çdo kohë.
          </li>
          <li>Nuk përdorim cookie reklamash ose gjurmimi, prandaj nuk të kërkojmë pëlqim për cookie.</li>
        </ul>
      ),
    },
  ];

  return (
    <LegalPage
      title="Privatësia dhe cookies"
      updated="2026-12-12"
      intro={
        <p>
          Kjo faqe shpjegon cilat të dhëna personale mbledhim, pse, kujt ua japim, sa kohë i mbajmë dhe si mund t&apos;i
          shkarkosh ose t&apos;i fshish. Për të dhënat përgjigjet {business.legalName}; si të na kontaktosh, e gjen në fund
          të faqes.
        </p>
      }
      sections={sections}
    />
  );
}
