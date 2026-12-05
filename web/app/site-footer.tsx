import Link from "next/link";
import { Banknote, CreditCard, Mail, RotateCcw, ShieldCheck, Truck } from "@/components/icons";
import { BrandLogo } from "./site-header";
import { STANDARD_DELIVERY_FEE_MINOR } from "./delivery";
import { formatPrice } from "./format-price";
import InstallAppButton from "./install-app";
import { loadCardPayments } from "./card-payments";
import styles from "./site-footer.module.css";

const assurances = [
  { icon: Truck, title: "Dërgesë për çdo dyqan", text: `${formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR")} për dërgesë, me gjurmim për çdo paketë.` },
  // Without card payment (see card-payments.ts) the cash text stands alone.
  { icon: Banknote, title: "Paguaj në dorëzim", text: "Ose me kartë përmes Raiffeisen Bank.", textWithoutCard: "Paguan korrierit kur merr paketën." },
  { icon: RotateCcw, title: "Kthime të thjeshta", text: "Kërko kthimin direkt nga porosia jote." },
  { icon: ShieldCheck, title: "Dyqane të verifikuara", text: "Çdo shitës miratohet para se të shesë." },
];

const columns = [
  {
    title: "Blej",
    links: [
      { href: "/search", label: "Të gjitha produktet" },
      { href: "/merchants", label: "Dyqanet" },
      { href: "/account#te-ruajtura", label: "Të ruajturat" },
      { href: "/cart", label: "Shporta" },
    ],
  },
  {
    title: "Ndihmë",
    links: [
      { href: "/orders/track", label: "Gjurmo porosinë" },
      { href: "/account", label: "Porositë e mia" },
      { href: "/account", label: "Kthimet dhe rimbursimet" },
      { href: "mailto:support@shopclass.al", label: "Na kontakto" },
    ],
  },
  {
    title: "Për shitësit",
    links: [
      { href: "/seller", label: "Bëhu shitës" },
      { href: "/seller", label: "Paneli i shitësit" },
    ],
  },
];

export default async function SiteFooter() {
  const cardPayments = await loadCardPayments();
  return (
    <footer className={styles.footer}>
      <div className={styles.assurances}>
        <ul className={`${styles.assuranceList} container-page`}>
          {assurances.map(({ icon: Icon, title, text, textWithoutCard }) => (
            <li key={title} className={styles.assurance}>
              <span className={styles.assuranceIcon}>
                <Icon className={styles.assuranceSvg} aria-hidden="true" />
              </span>
              <span>
                <span className={styles.assuranceTitle}>{title}</span>
                <span className={styles.assuranceText}>{!cardPayments && textWithoutCard ? textWithoutCard : text}</span>
              </span>
            </li>
          ))}
        </ul>
      </div>
      <div className={`${styles.columns} container-page`}>
        <div className={styles.about}>
          <BrandLogo full />
          <p className={styles.aboutText}>
            Tregu shqiptar ku Pantreg dhe dyqanet partnere të miratuara shesin në një vend, me çmime me TVSH të përfshirë.
          </p>
          <a href="mailto:support@shopclass.al" className={styles.supportLink}>
            <Mail className={styles.smallIcon} aria-hidden="true" />
            support@shopclass.al
          </a>
        </div>
        {columns.map((column) => (
          <nav key={column.title} aria-label={column.title}>
            <h2 className={styles.columnTitle}>{column.title}</h2>
            <ul className={styles.columnLinks}>
              {column.links.map((link) => (
                <li key={link.label}>
                  {link.href.startsWith("mailto:") ? (
                    <a className={styles.columnLink} href={link.href}>{link.label}</a>
                  ) : (
                    <Link className={styles.columnLink} href={link.href}>{link.label}</Link>
                  )}
                </li>
              ))}
              {column.title === "Ndihmë" && (
                <InstallAppButton className={styles.columnLink} listItem />
              )}
            </ul>
          </nav>
        ))}
      </div>
      <div className={styles.bottom}>
        <div className={`${styles.bottomRow} container-page`}>
          <p>© {new Date().getFullYear()} Pantreg. Të gjitha çmimet përfshijnë TVSH-në.</p>
          <div className={styles.payments}>
            <span className={styles.payment}><Banknote className={styles.smallIcon} aria-hidden="true" /> Para në dorë</span>
            {cardPayments && <span className={styles.payment}><CreditCard className={styles.smallIcon} aria-hidden="true" /> Kartë · Raiffeisen</span>}
          </div>
        </div>
      </div>
    </footer>
  );
}
