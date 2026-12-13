import type { Metadata } from "next";
import Link from "next/link";
import { business } from "../business";
import { loadCardPayments } from "../card-payments";
import { STANDARD_DELIVERY_FEE_MINOR } from "../delivery";
import { DEFAULT_DELIVERY_DAYS } from "../delivery-estimate";
import { formatPrice } from "../format-price";
import LegalPage, { type LegalSection } from "../legal/legal-page";
import { returnWindowDays } from "../return-requests";

export const metadata: Metadata = {
  title: "Kushtet e përdorimit",
  description: "Si funksionon blerja në Pantreg: kush të shet, porosia, çmimet, dërgesa, pagesa, anulimi, kthimet dhe vlerësimet.",
  alternates: { canonical: "/kushtet" },
};

// Installment financing is offered only when checkout offers it (see checkout-form.tsx).
const installmentsEnabled = process.env.NEXT_PUBLIC_INSTALLMENTS_ENABLED === "true";

export default async function TermsPage() {
  const cardPayments = await loadCardPayments();
  const fee = formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR");
  const sections: LegalSection[] = [
    {
      id: "kush-shet",
      title: "Kush të shet",
      body: (
        <>
          <p>
            Pantreg është treg online. Disa produkte i shet vetë Pantreg; të tjerat i shesin dyqane partnere që ekipi
            ynë i ka shqyrtuar dhe miratuar para se të shesin. Te çdo produkt shkruhet “Shitet nga” dhe emri i shitësit.
          </p>
          <p>
            Çdo shitës e nis vetë pakon me artikujt e vet, dhe fatura për ata artikuj dhe për dërgesën e tyre lëshohet
            në emër të tij. Nëse në një porosi blen nga disa dyqane, merr një pako dhe një faturë nga secili.
          </p>
        </>
      ),
    },
    {
      id: "porosia",
      title: "Porosia",
      body: (
        <>
          <p>
            Porosia dërgohet kur e konfirmon në arkë. Pastaj kontrollojmë që artikujt janë në stok dhe, kur duhet, e
            verifikojmë porosinë. Porosia është pranuar kur statusi i saj bëhet “E konfirmuar”
            {cardPayments ? " (pagesë në dorëzim) ose “U pagua” (kartë)" : ""}.
          </p>
          <p>
            Nëse një artikull nuk është më në stok ose porosia nuk e kalon verifikimin, porosia anulohet
            {cardPayments ? "; nëse e ke paguar tashmë me kartë, paratë të kthehen në kartë" : ""}. Të dërgojmë email
            kur e marrim porosinë, kur konfirmohet, kur niset dhe kur dorëzohet, si edhe nëse anulohet.
          </p>
        </>
      ),
    },
    {
      id: "cmimet",
      title: "Çmimet",
      body: (
        <p>
          Çmimet janë në euro (€) dhe përfshijnë TVSH-në. Vlen çmimi që shfaqet në arkë kur e dërgon porosinë.
          Kuponët zbriten në arkë, sipas kushteve të secilit kupon.
        </p>
      ),
    },
    {
      id: "dergesa",
      title: "Dërgesa",
      body: (
        <>
          <p>
            Dërgojmë vetëm në adresa në Kosovë. Çdo dyqan e nis pakon e vet, dhe dërgesa kushton {fee} për çdo dyqan
            nga i cili blen. Shuma e plotë shfaqet në arkë para se të porositësh.
          </p>
          <p>
            Koha e dërgesës shfaqet te çdo produkt në ditë pune: zakonisht {DEFAULT_DELIVERY_DAYS.min}–
            {DEFAULT_DELIVERY_DAYS.max} ditë pune, ose aq sa ka caktuar shitësi. Është vlerësim, jo afat i garantuar.
            Pasi pakoja niset, numrin e gjurmimit e sheh te porosia ose te <Link href="/orders/track">Gjurmo porosinë</Link>.
          </p>
        </>
      ),
    },
    {
      id: "pagesa",
      title: "Pagesa",
      body: (
        <>
          {cardPayments ? (
            <p>
              Mund të paguash me para në dorë kur korrieri ta sjell pakon, ose me kartë në faqen e sigurt të Raiffeisen
              Bank Kosovo. Të dhënat e kartës i shkruan vetëm në faqen e bankës; Pantreg nuk i sheh dhe nuk i ruan.
            </p>
          ) : (
            <p>Paguan me para në dorë, kur korrieri ta sjell pakon.</p>
          )}
          {installmentsEnabled && (
            <p>
              Për blerje me këste dërgon një kërkesë për financim te banka që zgjedh. Kërkesa nuk është miratim:
              miratimin dhe kushtet e kësteve i vendos banka.
            </p>
          )}
        </>
      ),
    },
    {
      id: "anulimi",
      title: "Anulimi",
      body: (
        <>
          <p>
            Nëse ke llogari, mund ta anulosh vetë porosinë te <Link href="/account">Llogaria ime</Link> derisa ajo nuk
            është konfirmuar ende. Butoni “Anulo porosinë” shfaqet vetëm sa kohë anulimi është i mundur.
          </p>
          <p>
            Pasi porosia konfirmohet, nuk anulohet më nga llogaria. Pasi ta marrësh pakon, mund ta kthesh sipas
            rregullave te <Link href="/kthimet">Kthimet dhe rimbursimet</Link>. Për pyetje, na shkruaj te{" "}
            <a href={`mailto:${business.supportEmail}`}>{business.supportEmail}</a>.
          </p>
        </>
      ),
    },
    {
      id: "kthimet",
      title: "Kthimet",
      body: (
        <p>
          Ke {returnWindowDays} ditë nga dorëzimi për të kërkuar kthimin e një produkti. Si ta kërkosh, si kontrollohet
          produkti dhe si të kthehen paratë, e shpjegojmë te <Link href="/kthimet">Kthimet dhe rimbursimet</Link>.
        </p>
      ),
    },
    {
      id: "vleresimet",
      title: "Vlerësimet",
      body: (
        <>
          <p>
            Mund ta vlerësosh një produkt pasi porosia të jetë dorëzuar. Çdo vlerësim dhe çdo foto shqyrtohet nga ekipi
            ynë dhe publikohet vetëm pasi miratohet. Nuk miratojmë vlerësime fyese, reklama, të dhëna personale ose
            përmbajtje pa lidhje me produktin.
          </p>
          <p>Para se të ngarkohet një foto, i hiqen vendndodhja dhe metadatat e tjera.</p>
        </>
      ),
    },
    {
      id: "llogaria",
      title: "Llogaria",
      body: (
        <p>
          Mbaje fjalëkalimin vetëm për vete. Të dhënat mund t&apos;i ndryshosh ose t&apos;i shkarkosh, dhe llogarinë mund ta
          fshish në çdo kohë te <Link href="/account">Llogaria ime</Link>. Si i trajtojmë të dhënat, e shpjegojmë te{" "}
          <Link href="/privatesia">Privatësia dhe cookies</Link>.
        </p>
      ),
    },
    {
      id: "pyetje",
      title: "Pyetje dhe ankesa",
      body: (
        <p>
          Për çdo pyetje ose ankesë për një porosi, na shkruaj te{" "}
          <a href={`mailto:${business.supportEmail}`}>{business.supportEmail}</a> ose na telefono në{" "}
          {business.supportPhone} ({business.supportHours}). Shëno numrin e porosisë, që të të përgjigjemi më shpejt.
        </p>
      ),
    },
  ];

  return (
    <LegalPage
      title="Kushtet e përdorimit"
      updated="2026-12-12"
      intro={
        <p>
          Këto kushte vlejnë kur përdor Pantreg dhe kur blen këtu. Duke krijuar llogari ose duke bërë një porosi, i
          pranon ato. Si i trajtojmë të dhënat e tua, e shpjegojmë te <Link href="/privatesia">Privatësia dhe cookies</Link>.
        </p>
      }
      sections={sections}
    />
  );
}
