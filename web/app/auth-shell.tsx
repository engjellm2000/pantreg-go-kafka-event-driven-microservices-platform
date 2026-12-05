import type { ReactNode } from "react";
import { Banknote, Heart, Package, TicketPercent } from "@/components/icons";

const benefits = [
  { Icon: TicketPercent, text: "5 € zbritje në porosinë e parë prej 30 € e lart" },
  { Icon: Package, text: "Ndiq porositë dhe kthimet në një vend" },
  { Icon: Heart, text: "Ruaj produktet dhe merr njoftim kur u ulet çmimi" },
  { Icon: Banknote, text: "Paguaj në dorëzim, pa parapagim" },
];

/**
 * Sign-in, sign-up, verification and password pages: the form beside a black
 * brand panel. On phones the panel shrinks to a strip above the form.
 */
export default function AuthShell({ children }: { children: ReactNode }) {
  return (
    <main className="auth-page auth-split">
      <aside className="auth-brand" aria-label="Pse të kesh llogari në Pantreg">
        <div aria-hidden="true" className="auth-brand-glow" />
        {/* eslint-disable-next-line @next/next/no-img-element -- static brand art, already sized */}
        <img className="auth-brand-logo" src="/brand/pantreg-logo.webp" alt="" width={768} height={471} decoding="async" />
        <p className="auth-brand-slogan">Rrembe ofertën.</p>
        <ul className="auth-brand-list">
          {benefits.map(({ Icon, text }) => (
            <li key={text}><Icon aria-hidden="true" />{text}</li>
          ))}
        </ul>
      </aside>
      <div className="auth-main">{children}</div>
    </main>
  );
}
