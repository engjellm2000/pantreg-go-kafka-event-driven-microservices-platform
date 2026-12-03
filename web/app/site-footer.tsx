import Link from "next/link";
import { Banknote, CreditCard, Mail, RotateCcw, ShieldCheck, Truck } from "@/components/icons";
import { BrandLogo } from "./site-header";
import { STANDARD_DELIVERY_FEE_MINOR } from "./delivery";
import { formatPrice } from "./format-price";

const assurances = [
  { icon: Truck, title: "Dërgesë për çdo dyqan", text: `${formatPrice(STANDARD_DELIVERY_FEE_MINOR, "EUR")} për dërgesë, me gjurmim për çdo paketë.` },
  { icon: Banknote, title: "Paguaj në dorëzim", text: "Ose me kartë përmes Raiffeisen Bank." },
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

export default function SiteFooter() {
  return (
    <footer className="mt-16 border-t border-line bg-surface">
      <div className="border-b border-line">
        <ul className="container-page grid gap-6 py-8 sm:grid-cols-2 lg:grid-cols-4">
          {assurances.map(({ icon: Icon, title, text }) => (
            <li key={title} className="flex gap-3">
              <span className="grid size-10 shrink-0 place-items-center rounded-full bg-brand-50 text-brand-700">
                <Icon className="size-5" aria-hidden="true" />
              </span>
              <span>
                <span className="block text-[14px] font-semibold text-ink">{title}</span>
                <span className="block text-[13px] text-muted">{text}</span>
              </span>
            </li>
          ))}
        </ul>
      </div>
      <div className="container-page grid gap-10 py-10 md:grid-cols-[1.4fr_repeat(3,1fr)]">
        <div className="max-w-xs">
          <BrandLogo />
          <p className="mt-3 text-[13.5px] text-muted">
            Tregu shqiptar ku ShopClass dhe dyqanet partnere të miratuara shesin në një vend, me çmime me TVSH të përfshirë.
          </p>
          <a href="mailto:support@shopclass.al" className="mt-4 inline-flex items-center gap-2 text-[13.5px] font-medium text-brand-700 hover:underline">
            <Mail className="size-4" aria-hidden="true" />
            support@shopclass.al
          </a>
        </div>
        {columns.map((column) => (
          <nav key={column.title} aria-label={column.title}>
            <h2 className="text-[13px] font-semibold uppercase tracking-wide text-ink">{column.title}</h2>
            <ul className="mt-3 space-y-2">
              {column.links.map((link) => (
                <li key={link.label}>
                  {link.href.startsWith("mailto:") ? (
                    <a className="text-[13.5px] text-muted hover:text-brand-700" href={link.href}>{link.label}</a>
                  ) : (
                    <Link className="text-[13.5px] text-muted hover:text-brand-700" href={link.href}>{link.label}</Link>
                  )}
                </li>
              ))}
            </ul>
          </nav>
        ))}
      </div>
      <div className="border-t border-line bg-canvas">
        <div className="container-page flex flex-col gap-3 py-4 text-[12.5px] text-muted sm:flex-row sm:items-center sm:justify-between">
          <p>© {new Date().getFullYear()} ShopClass. Të gjitha çmimet përfshijnë TVSH-në.</p>
          <div className="flex items-center gap-3">
            <span className="flex items-center gap-1.5"><Banknote className="size-4" aria-hidden="true" /> Para në dorë</span>
            <span className="flex items-center gap-1.5"><CreditCard className="size-4" aria-hidden="true" /> Kartë · Raiffeisen</span>
          </div>
        </div>
      </div>
    </footer>
  );
}
