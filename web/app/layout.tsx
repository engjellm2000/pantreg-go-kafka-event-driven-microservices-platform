import type { Metadata } from "next";
import { CartProvider } from "./cart-provider";
import SiteFooter from "./site-footer";
import SiteHeader from "./site-header";
import ServiceWorkerRegister from "./service-worker-register";
import OfflineStatus from "./offline-status";
import InstallApp from "./install-app";
import { FavoritesProvider } from "./favorites-provider";
import "./styles.css";
import "./commerce.css";

export const metadata: Metadata = {
  title: { default: "ShopClass | Zbulo diçka tënden.", template: "%s | ShopClass" },
  description: "Zbulo produktet e ShopClass dhe dyqaneve partnere të miratuara. Shiko shitësin dhe çmimin, pastaj zgjidh me qetësi.",
  alternates: { canonical: "/", languages: { sq: "/" } },
};

const visualWorldContract = `<!--
THESIS: ShopClass is a clear Albanian marketplace with the warmth and restraint of well-kept leather goods, not a generic mint commerce template.
OWN-WORLD: Parchment, saddle leather, espresso, olive, oxblood, and aged brass; shared color roles carry across every storefront and account surface.
STORY: Customers browse approved marketplace listings and see seller and price, while the same calm hierarchy supports checkout, order tracking, sellers, and administrators.
FIRST VIEWPORT: A quiet parchment header; an Albanian marketplace promise and search action at left; catalog-derived listing cards on a tonal leather stage at right, clearly labeled as examples in preview mode.
FORM: User-pinned old-money leather palette overrides direction seed 71869849; applied to the existing light marketplace, with a real catalog rather than lifestyle imagery or invented proof.
-->`;

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="sq" data-scroll-behavior="smooth">
      <body>
        <ServiceWorkerRegister />
        <OfflineStatus />
        <InstallApp />
        <template dangerouslySetInnerHTML={{ __html: visualWorldContract }} />
        <CartProvider>
          <FavoritesProvider>
            <SiteHeader />
            <div id="main-content" tabIndex={-1}>{children}</div>
            <SiteFooter />
          </FavoritesProvider>
        </CartProvider>
      </body>
    </html>
  );
}
