import Link from "next/link";
import type { ReactNode } from "react";
import { ChevronRight, Info } from "@/components/icons";
import { business, isPlaceholder } from "../business";
import styles from "./legal.module.css";

export { legalPages } from "./legal-pages";

export type LegalSection = { id: string; title: string; body: ReactNode };

/** "2026-12-11" → "11.12.2026", the date format the rest of the site uses. */
function displayDate(isoDate: string) {
  const [year, month, day] = isoDate.split("-");
  return `${day}.${month}.${year}`;
}

/**
 * Marks a statement that waits for the owner's answer, so a reader never takes
 * a draft for a promise.
 */
export function Pending() {
  return <mark className={styles.pending}>[në pritje të konfirmimit]</mark>;
}

/** The company behind Pantreg and how to reach support, closing every legal page. */
function CompanyDetails() {
  const phoneHref = `tel:${business.supportPhone.replace(/[^+\d]/g, "")}`;
  return (
    <section aria-labelledby="legal-company" className={styles.company}>
      <h2 id="legal-company" className={styles.companyTitle}>Kush jemi</h2>
      {isPlaceholder && (
        <p className={styles.placeholderNote}>
          <Info className={styles.noteIcon} aria-hidden="true" />
          Këto të dhëna janë shembuj dhe zëvendësohen me të dhënat e kompanisë para hapjes.
        </p>
      )}
      <dl className={styles.companyList}>
        <div><dt>Kompania</dt><dd>{business.legalName}</dd></div>
        <div><dt>NUI (numri unik identifikues)</dt><dd>{business.businessNumber}</dd></div>
        <div><dt>Adresa</dt><dd>{business.address}</dd></div>
        <div><dt>Email</dt><dd><a href={`mailto:${business.supportEmail}`}>{business.supportEmail}</a></dd></div>
        <div><dt>Telefoni</dt><dd><a href={phoneHref}>{business.supportPhone}</a></dd></div>
        <div><dt>Orari i ndihmës</dt><dd>{business.supportHours}</dd></div>
      </dl>
    </section>
  );
}

/**
 * A legal or help page: title, the date its text last changed, an on-page
 * contents list, the sections with linkable headings, then the company details.
 */
export default function LegalPage({ title, updated, intro, sections, children }: {
  title: string;
  /** ISO date (YYYY-MM-DD) the text last changed; change it with the text. */
  updated: string;
  intro: ReactNode;
  sections: LegalSection[];
  /** Extra content after the sections, before the company details. */
  children?: ReactNode;
}) {
  return (
    <main className={`${styles.page} container-page`}>
      <nav aria-label="Gjurma e navigimit" className={styles.breadcrumbs}>
        <ol className={styles.crumbs}>
          <li><Link href="/" className={styles.crumbLink}>Kryefaqja</Link></li>
          <li aria-hidden="true"><ChevronRight className={styles.crumbIcon} /></li>
          <li aria-current="page">{title}</li>
        </ol>
      </nav>
      <article className={styles.layout} aria-labelledby="legal-title">
        <header className={styles.header}>
          <h1 id="legal-title" className={styles.title}>{title}</h1>
          <p className={styles.updated}>
            Përditësuar më <time dateTime={updated}>{displayDate(updated)}</time>
          </p>
          <div className={styles.intro}>{intro}</div>
        </header>
        <nav aria-labelledby="legal-contents" className={styles.contents}>
          <h2 id="legal-contents" className={styles.contentsTitle}>Në këtë faqe</h2>
          <ol className={styles.contentsList}>
            {sections.map((section) => (
              <li key={section.id}><a className={styles.contentsLink} href={`#${section.id}`}>{section.title}</a></li>
            ))}
          </ol>
        </nav>
        <div className={styles.body}>
          {sections.map((section) => (
            <section key={section.id} id={section.id} aria-labelledby={`${section.id}-title`} className={styles.section}>
              <h2 id={`${section.id}-title`} className={styles.sectionTitle}>{section.title}</h2>
              <div className={styles.prose}>{section.body}</div>
            </section>
          ))}
          {children}
          <CompanyDetails />
        </div>
      </article>
    </main>
  );
}
