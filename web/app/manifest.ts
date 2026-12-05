import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "Pantreg – Rrembe ofertën",
    short_name: "Pantreg",
    description: "Rrembe ofertën: produkte nga Pantreg dhe dyqanet partnere.",
    start_url: "/",
    scope: "/",
    display: "standalone",
    background_color: "#141414",
    theme_color: "#141414",
    lang: "sq",
    shortcuts: [
      { name: "Kërko produkte", short_name: "Kërko", url: "/search" },
      { name: "Shporta", short_name: "Shporta", url: "/cart" },
      { name: "Porositë", short_name: "Porositë", url: "/account#porosite" },
      { name: "Portal i shitësit", short_name: "Shitës", url: "/seller" },
    ],
    icons: [
      { src: "/brand/icon-192.png", sizes: "192x192", type: "image/png", purpose: "any" },
      { src: "/brand/icon-512.png", sizes: "512x512", type: "image/png", purpose: "any" },
      { src: "/brand/icon-maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
    ],
  };
}
