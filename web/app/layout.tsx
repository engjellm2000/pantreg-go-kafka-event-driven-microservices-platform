import type { Metadata } from "next";
import { CartProvider } from "./cart-provider";
import SiteFooter from "./site-footer";
import SiteHeader from "./site-header";
import ServiceWorkerRegister from "./service-worker-register";
import OfflineStatus from "./offline-status";
import InstallApp from "./install-app";
import { FavoritesProvider } from "./favorites-provider";
import { Suspense } from "react";
import { Toaster } from "@/components/toast";
import NavigationProgress from "./navigation-progress";
import "./globals.css";
import styles from "./layout.module.css";

export const metadata: Metadata = {
  title: { default: "ShopClass | Blej online nga dyqane të verifikuara", template: "%s | ShopClass" },
  description: "Zbulo produktet e ShopClass dhe dyqaneve partnere të miratuara. Shiko shitësin dhe çmimin, pastaj zgjidh me qetësi.",
  alternates: { canonical: "/", languages: { sq: "/" } },
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="sq" data-scroll-behavior="smooth">
      <body className={styles.body}>
        <Suspense fallback={null}><NavigationProgress /></Suspense>
        <ServiceWorkerRegister />
        <OfflineStatus />
        <InstallApp />
        <CartProvider>
          <FavoritesProvider>
            <SiteHeader />
            <div id="main-content" tabIndex={-1} className={styles.main}>{children}</div>
            <SiteFooter />
            <Toaster />
          </FavoritesProvider>
        </CartProvider>
      </body>
    </html>
  );
}
