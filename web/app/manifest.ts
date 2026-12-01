import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "ShopClass",
    short_name: "ShopClass",
    description: "Produkte nga ShopClass dhe partnerët.",
    start_url: "/",
    scope: "/",
    display: "standalone",
    background_color: "#f3eddf",
    theme_color: "#37271f",
    lang: "sq",
    shortcuts: [
      { name: "Kërko produkte", short_name: "Kërko", url: "/search" },
      { name: "Shporta", short_name: "Shporta", url: "/cart" },
      { name: "Porositë", short_name: "Porositë", url: "/account#porosite" },
      { name: "Portal i shitësit", short_name: "Shitës", url: "/seller" },
    ],
    icons: [
      {
        src: "/icon.svg",
        sizes: "any",
        type: "image/svg+xml",
        purpose: "any",
      },
      {
        src: "/icon.svg",
        sizes: "any",
        type: "image/svg+xml",
        purpose: "maskable",
      },
    ],
  };
}
