import type { Metadata, Viewport } from "next";
import { CartProvider } from "./cart-provider";
import SiteFooter from "./site-footer";
import SiteHeader from "./site-header";
import SavedCartSync from "./saved-cart-sync";
import ServiceWorkerRegister from "./service-worker-register";
import OfflineStatus from "./offline-status";
import { FavoritesProvider } from "./favorites-provider";
import { Suspense } from "react";
import { Toaster } from "@/components/toast";
import NavigationProgress from "./navigation-progress";
import "./globals.css";
import { IconSprite } from "@/components/icons";
import { imageFailureScript } from "./product-artwork";
import styles from "./layout.module.css";

export const metadata: Metadata = {
  title: { default: "Pantreg – Rrembe ofertën | Blej online nga dyqane të verifikuara", template: "%s | Pantreg" },
  description: "Rrembe ofertën në Pantreg: produkte nga Pantreg dhe dyqane partnere të miratuara, me çmime me TVSH të përfshirë. Shiko shitësin dhe çmimin, pastaj zgjidh me qetësi.",
  applicationName: "Pantreg",
  alternates: { canonical: "/", languages: { sq: "/" } },
};

export const viewport: Viewport = { themeColor: "#141414" };

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="sq" data-scroll-behavior="smooth">
      <body className={styles.body}>
        <IconSprite />
        <script dangerouslySetInnerHTML={{ __html: imageFailureScript }} />
        <Suspense fallback={null}><NavigationProgress /></Suspense>
        <ServiceWorkerRegister />
        <OfflineStatus />
        <CartProvider>
          <FavoritesProvider>
            <SiteHeader />
            <div id="main-content" tabIndex={-1} className={styles.main}>{children}</div>
            <SiteFooter />
            <Toaster />
            <SavedCartSync />
          </FavoritesProvider>
        </CartProvider>
      </body>
    </html>
  );
}
