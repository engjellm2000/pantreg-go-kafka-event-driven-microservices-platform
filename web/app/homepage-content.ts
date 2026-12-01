import { categoryTree } from "./category-tree";

export const homepageSectionTypes = [
  "hero",
  "category_campaigns",
  "product_collection",
  "offers",
  "category_products",
  "category_links",
  "promo_banner",
  "editorial",
  "trust_points",
  "popular_products",
  "product_discovery",
  "seller_directory",
  "shopping_guide",
] as const;

export type HomepageSectionType = (typeof homepageSectionTypes)[number];

export type HomepageItem = { title: string; description: string };

export type HomepageSection = {
  id: string;
  type: HomepageSectionType;
  enabled: boolean;
  title: string;
  description: string;
  productIds: string[];
  category: string;
  categories: string[];
  items?: HomepageItem[];
  cta: { label: string; href: string };
};

export type HomepageConfiguration = {
  sections: HomepageSection[];
};

export type HomepageAdminResponse = {
  draft: HomepageConfiguration | null;
  published: HomepageConfiguration | null;
  updatedAt: string | null;
  publishedAt: string | null;
};

export const defaultHomepageConfiguration: HomepageConfiguration = {
  sections: [
    {
      id: "hero",
      type: "hero",
      enabled: true,
      title: "Zbulo diçka tënden.",
      description: "ShopClass dhe dyqane partnere të miratuara, bashkë në një vend. Shih kush e shet dhe sa kushton, pastaj zgjidh me qetësi.",
      productIds: [],
      category: "",
      categories: [],
      cta: { label: "Zbulo produktet", href: "/search" },
    },
    {
      id: "campaigns",
      type: "category_campaigns",
      enabled: true,
      title: "Një treg. Shumë mënyra për të zbuluar.",
      description: "Hap një kategori dhe gjej zgjedhjet nga ShopClass dhe dyqanet partnere.",
      productIds: [],
      category: "",
      categories: categoryTree.slice(0, 2).map((item) => item.name),
      cta: { label: "", href: "" },
    },
    {
      id: "offers",
      type: "offers",
      enabled: true,
      title: "Ofertat e momentit.",
      description: "Çmime promocionale të shënuara nga dyqanet në katalog.",
      productIds: [],
      category: "",
      categories: [],
      cta: { label: "Shfleto të gjitha", href: "/search" },
    },
    {
      id: "picks",
      type: "product_collection",
      enabled: true,
      title: "Zgjedhjet tona.",
      description: "Një përzgjedhje nga ShopClass dhe dyqanet partnere.",
      productIds: [],
      category: "",
      categories: [],
      cta: { label: "Zbulo më shumë", href: "/search" },
    },
    {
      id: "market-proof",
      type: "trust_points",
      enabled: true,
      title: "Shih qartë. Zgjidh lirshëm.",
      description: "Një treg i përbashkët, me informacionin kryesor aty ku të duhet.",
      productIds: [],
      category: "",
      categories: [],
      items: [
        { title: "Shitësi është i dukshëm", description: "ShopClass ose një dyqan partner i miratuar, te vetë listimi." },
        { title: "Çmimi, përpara vendimit", description: "Kontrollo ofertën përpara se ta shtosh në shportë." },
        { title: "Porosit sipas mënyrës tënde", description: "Mund të vazhdosh edhe si mysafir, pa krijuar llogari." },
      ],
      cta: { label: "", href: "" },
    },
    {
      id: "popular",
      type: "popular_products",
      enabled: true,
      title: "Të kërkuara nga blerësit.",
      description: "Listime partnerësh me të paktën pesë porosi të paguara gjatë 30 ditëve të fundit.",
      productIds: [],
      category: "",
      categories: [],
      cta: { label: "Shfleto partnerët", href: "/search?merchantType=PARTNER" },
    },
    {
      id: "technology",
      type: "category_products",
      enabled: true,
      title: "Teknologji",
      description: "Listime aktuale, me markën dhe shitësin pranë çdo produkti.",
      productIds: [],
      category: "Teknologji",
      categories: [],
      cta: { label: "Shiko të gjitha", href: "" },
    },
    {
      id: "care",
      type: "category_products",
      enabled: true,
      title: "Bukuri & kujdes",
      description: "Listime aktuale, me markën dhe shitësin pranë çdo produkti.",
      productIds: [],
      category: "Bukuri & kujdes",
      categories: [],
      cta: { label: "Shiko të gjitha", href: "" },
    },
    {
      id: "fashion",
      type: "category_products",
      enabled: true,
      title: "Modë",
      description: "Listime aktuale, me markën dhe shitësin pranë çdo produkti.",
      productIds: [],
      category: "Modë",
      categories: [],
      cta: { label: "Shiko të gjitha", href: "" },
    },
    {
      id: "home",
      type: "category_products",
      enabled: true,
      title: "Shtëpi & kuzhinë",
      description: "Listime aktuale, me markën dhe shitësin pranë çdo produkti.",
      productIds: [],
      category: "Shtëpi & kuzhinë",
      categories: [],
      cta: { label: "Shiko të gjitha", href: "" },
    },
    {
      id: "categories",
      type: "category_links",
      enabled: true,
      title: "Çfarë po kërkon sot?",
      description: "Nis nga një kategori. Zgjedhjet dhe filtrat e plotë të presin te rezultatet.",
      productIds: [],
      category: "",
      categories: categoryTree.map((item) => item.name),
      cta: { label: "", href: "" },
    },
    {
      id: "market-note",
      type: "editorial",
      enabled: true,
      title: "Shih qartë. Zgjidh lirshëm.",
      description: "Një treg i përbashkët, me shitësin dhe çmimin pranë çdo zgjedhjeje.",
      productIds: [],
      category: "",
      categories: [],
      cta: { label: "", href: "" },
    },
    {
      id: "product-discovery",
      type: "product_discovery",
      enabled: true,
      title: "Produktet e fundit që pe",
      description: "",
      productIds: [],
      category: "",
      categories: [],
      items: [{ title: "Mund të të pëlqejnë", description: "Zgjedhje të ngjashme sipas kategorisë, shitësit dhe çmimit." }],
      cta: { label: "", href: "" },
    },
    {
      id: "seller-directory",
      type: "seller_directory",
      enabled: true,
      title: "Shfleto sipas shitësit.",
      description: "Njihu me dyqanet e miratuara dhe shfleto listimet e secilit.",
      productIds: [],
      category: "",
      categories: [],
      cta: { label: "", href: "" },
    },
    {
      id: "shopping-guide",
      type: "shopping_guide",
      enabled: true,
      title: "Një zgjedhje e mirë fillon me qartësi.",
      description: "Krahaso listimet, kontrollo shitësin dhe çmimin, pastaj porosit në mënyrën që të përshtatet. Llogaria nuk është kusht.",
      productIds: [],
      category: "",
      categories: [],
      items: [
        { title: "Nis me kërkimin tënd", description: "Kërko produktin ose hap një kategori që të intereson." },
        { title: "Shiko kush shet", description: "Emri i dyqanit dhe çmimi janë pranë produktit." },
        { title: "Vendos vetë", description: "Shto në shportë dhe përfundo porosinë me ose pa llogari." },
      ],
      cta: { label: "Ndiq porosinë", href: "/orders/track" },
    },
    {
      id: "seller-invitation",
      type: "promo_banner",
      enabled: true,
      title: "Ke një dyqan? Le ta zbulojnë më shumë njerëz.",
      description: "Apliko për t’u bërë shitës partner në ShopClass. Pas miratimit, mund të krijosh dhe të menaxhosh listimet e tua në të njëjtin treg.",
      productIds: [],
      category: "",
      categories: [],
      cta: { label: "Apliko si shitës", href: "/seller" },
    },
  ],
};

export function isHomepageConfiguration(value: unknown): value is HomepageConfiguration {
  if (!value || typeof value !== "object" || !Array.isArray((value as HomepageConfiguration).sections)) {
    return false;
  }
  const sections = (value as HomepageConfiguration).sections;
  return sections.every((section) =>
    typeof section?.id === "string" &&
    homepageSectionTypes.includes(section.type) &&
    typeof section.enabled === "boolean" &&
    typeof section.title === "string" &&
    typeof section.description === "string" &&
    Array.isArray(section.productIds) &&
    section.productIds.every((id) => typeof id === "string") &&
    typeof section.category === "string" &&
    Array.isArray(section.categories) &&
    section.categories.every((category) => typeof category === "string") &&
    (section.items === undefined ||
      (Array.isArray(section.items) && section.items.every((item) =>
        typeof item?.title === "string" && typeof item.description === "string"))) &&
    typeof section.cta?.label === "string" &&
    typeof section.cta?.href === "string");
}

export async function getHomepageConfiguration(
  previewDraft = false,
  cookie = "",
): Promise<HomepageConfiguration | null> {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  const path = previewDraft ? "/v1/admin/homepage" : "/v1/homepage";
  const headers = new Headers();
  if (cookie) headers.set("cookie", cookie);

  try {
    const response = await fetch(`${gateway}${path}`, {
      headers,
      // The draft is per administrator; the published config is shared and
      // revalidated with the cached home page (publishing revalidates it).
      ...(previewDraft ? { cache: "no-store" as const } : { next: { revalidate: 60, tags: ["homepage"] } }),
      signal: AbortSignal.timeout(3_000),
    });
    if (!response.ok) {
      if (!previewDraft) console.warn("Could not load published homepage", response.status);
      return null;
    }
    const result: unknown = await response.json();
    if (!result || typeof result !== "object") return null;
    const content = previewDraft
      ? (result as HomepageAdminResponse).draft
      : (result as { config?: unknown }).config;
    return isHomepageConfiguration(content) ? content : null;
  } catch (error) {
    console.warn("Could not load homepage configuration", error);
    return null;
  }
}
