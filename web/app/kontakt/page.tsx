import type { Metadata } from "next";
import Link from "next/link";
import { Clock, Mail, Smartphone } from "@/components/icons";
import { business } from "../business";
import LegalPage, { type LegalSection } from "../legal/legal-page";
import styles from "../legal/legal.module.css";

export const metadata: Metadata = {
  title: "Kontakti",
  description: "Si të kontaktosh ekipin e ndihmës së Pantreg: email, telefon dhe orari.",
  alternates: { canonical: "/kontakt" },
};

export default function ContactPage() {
  const phoneHref = `tel:${business.supportPhone.replace(/[^+\d]/g, "")}`;
  const sections: LegalSection[] = [
    {
      id: "ndihma",
      title: "Ekipi i ndihmës",
      body: (
        <>
          <ul className={styles.cards}>
            <li className={styles.card}>
              <span className={styles.cardIcon}><Mail aria-hidden="true" /></span>
              <div>
                <h3 className={styles.cardTitle}>Email</h3>
                <p className={styles.cardText}><a href={`mailto:${business.supportEmail}`}>{business.supportEmail}</a></p>
              </div>
            </li>
            <li className={styles.card}>
              <span className={styles.cardIcon}><Smartphone aria-hidden="true" /></span>
              <div>
                <h3 className={styles.cardTitle}>Telefoni</h3>
                <p className={styles.cardText}><a href={phoneHref}>{business.supportPhone}</a></p>
              </div>
            </li>
            <li className={styles.card}>
              <span className={styles.cardIcon}><Clock aria-hidden="true" /></span>
              <div>
                <h3 className={styles.cardTitle}>Orari</h3>
                <p className={styles.cardText}>{business.supportHours}</p>
              </div>
            </li>
          </ul>
          <p>
            Kur shkruan për një porosi, shëno numrin e saj (për shembull #A1B2C3D4), që të të përgjigjemi më shpejt.
          </p>
        </>
      ),
    },
    {
      id: "pergjigje",
      title: "Përgjigje të shpejta",
      body: (
        <>
          <p>
            Shumë pyetje kanë përgjigje te <Link href="/ndihme">Qendra e ndihmës</Link>. Ndoshta të duhet edhe:
          </p>
          <ul>
            <li><Link href="/orders/track">Gjurmo porosinë</Link></li>
            <li><Link href="/kthimet">Kthimet dhe rimbursimet</Link></li>
            <li><Link href="/kushtet">Kushtet e përdorimit</Link></li>
            <li><Link href="/kushtet-per-shitesit">Kushtet për shitësit</Link></li>
          </ul>
        </>
      ),
    },
  ];

  return (
    <LegalPage
      title="Kontakti"
      updated="2026-12-12"
      intro={<p>Na shkruaj ose na telefono për një porosi, një kthim ose për shitjen në Pantreg.</p>}
      sections={sections}
    />
  );
}
