import type { Metadata } from "next";
import { CartProvider } from "./cart-provider";
import SiteFooter from "./site-footer";
import SiteHeader from "./site-header";
import ServiceWorkerRegister from "./service-worker-register";
import OfflineStatus from "./offline-status";
import InstallApp from "./install-app";
import { FavoritesProvider } from "./favorites-provider";
import { Suspense } from "react";
import { Toaster } from "sonner";
import NavigationProgress from "./navigation-progress";
import "./globals.css";

export const metadata: Metadata = {
  title: { default: "ShopClass | Blej online nga dyqane të verifikuara", template: "%s | ShopClass" },
  description: "Zbulo produktet e ShopClass dhe dyqaneve partnere të miratuara. Shiko shitësin dhe çmimin, pastaj zgjidh me qetësi.",
  alternates: { canonical: "/", languages: { sq: "/" } },
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="sq" data-scroll-behavior="smooth">
      <body className="flex min-h-dvh flex-col">
        <Suspense fallback={null}><NavigationProgress /></Suspense>
        <ServiceWorkerRegister />
        <OfflineStatus />
        <InstallApp />
        <CartProvider>
          <FavoritesProvider>
            <SiteHeader />
            <div id="main-content" tabIndex={-1} className="flex-1">{children}</div>
            <SiteFooter />
            <Toaster position="top-center" richColors closeButton containerAriaLabel="Njoftimet" toastOptions={{ duration: 3500, closeButtonAriaLabel: "Mbyll njoftimin" }} />
          </FavoritesProvider>
        </CartProvider>
      </body>
    </html>
  );
}
