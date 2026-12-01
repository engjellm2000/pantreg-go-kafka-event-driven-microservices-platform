"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import type { StoreProduct } from "../../cart-provider";
import { categoryTree, flattenCategoryTree } from "../../category-tree";
import {
  defaultHomepageConfiguration,
  homepageSectionTypes,
  isHomepageConfiguration,
  type HomepageAdminResponse,
  type HomepageConfiguration,
  type HomepageSection,
  type HomepageSectionType,
} from "../../homepage-content";

const categoryOptions = flattenCategoryTree();

const sectionTypeLabels: Record<HomepageSectionType, string> = {
  hero: "Krye (hero)",
  category_campaigns: "Fushata sipas kategorisë",
  product_collection: "Produkte të zgjedhura",
  offers: "Oferta aktive",
  category_products: "Produkte sipas kategorisë",
  category_links: "Lidhje kategorish",
  promo_banner: "Banner me thirrje për veprim",
  editorial: "Tekst informues",
  trust_points: "Pikat kryesore të tregut",
  popular_products: "Produktet më të kërkuara",
  product_discovery: "Produktet e shikuara së fundmi",
  seller_directory: "Dyqanet partnere",
  shopping_guide: "Udhëzuesi i blerjes",
};

function isStoreProduct(value: unknown): value is StoreProduct {
  if (!value || typeof value !== "object") return false;
  const product = value as Record<string, unknown>;
  return typeof product.id === "string" &&
    typeof product.name === "string" &&
    typeof product.priceMinor === "number" &&
    typeof product.currency === "string" &&
    typeof product.merchantName === "string" &&
    (product.merchantType === "OWN" || product.merchantType === "PARTNER") &&
    typeof product.category === "string";
}

function normalizeConfiguration(configuration: HomepageConfiguration): HomepageConfiguration {
  return {
    sections: configuration.sections.map((section) => ({
      ...section,
      productIds: section.productIds ?? [],
      category: section.category ?? "",
      categories: section.categories ?? [],
      items: section.items ?? [],
      cta: section.cta ?? { label: "", href: "" },
    })),
  };
}

function newSection(type: HomepageSectionType): HomepageSection {
  const id = `${type}-${crypto.randomUUID().slice(0, 8)}`;
  const defaults: Record<HomepageSectionType, Pick<HomepageSection, "title" | "description">> = {
    hero: { title: "Titulli yt", description: "Përshkruaj shkurt ofertën e dyqanit." },
    category_campaigns: { title: "Zbulo sipas kategorisë", description: "Lidhje të kuruara drejt kategorive." },
    product_collection: { title: "Produkte të zgjedhura", description: "Zgjidh produktet që dëshiron të nxjerrësh në pah." },
    offers: { title: "Ofertat e momentit", description: "Shfaqen vetëm ofertat me çmim krahasues të regjistruar." },
    category_products: { title: "Produkte sipas kategorisë", description: "Listime aktuale nga kjo kategori." },
    category_links: { title: "Eksploro kategoritë", description: "Zgjidh kategoritë që dëshiron të shfaqësh." },
    promo_banner: { title: "Një mesazh për vizitorët", description: "Shto pak kontekst dhe një veprim të qartë." },
    editorial: { title: "Një mesazh informues", description: "Përdor këtë hapësirë për informacion të dobishëm." },
    trust_points: { title: "Pikat kryesore", description: "Informacion i verifikuar për blerësit." },
    popular_products: { title: "Të kërkuara nga blerësit", description: "Listime partnerësh të renditura sipas porosive të paguara." },
    product_discovery: { title: "Produktet e shikuara së fundmi", description: "" },
    seller_directory: { title: "Shfleto sipas shitësit", description: "Dyqanet partnere të miratuara." },
    shopping_guide: { title: "Një zgjedhje e mirë fillon me qartësi.", description: "Ndihmo blerësit të kuptojnë hapat e porosisë." },
  };
  return {
    id,
    type,
    enabled: true,
    ...defaults[type],
    productIds: [],
    category: type === "category_products" ? categoryTree[0].name : "",
    categories: type === "category_links" || type === "category_campaigns"
      ? categoryTree.slice(0, 4).map(({ name }) => name)
      : [],
    items: type === "trust_points"
      ? [{ title: "Pika kryesore", description: "" }]
      : type === "shopping_guide"
        ? [{ title: "Hapi i parë", description: "" }]
        : type === "product_discovery"
          ? [{ title: "Mund të të pëlqejnë", description: "" }]
          : [],
    cta: type === "promo_banner" || type === "shopping_guide"
      ? { label: "Mëso më shumë", href: type === "shopping_guide" ? "/orders/track" : "/search" }
      : { label: "", href: "" },
  };
}

export default function LandingEditor() {
  const router = useRouter();
  const [configuration, setConfiguration] = useState<HomepageConfiguration>(structuredClone(defaultHomepageConfiguration));
  const [savedDraft, setSavedDraft] = useState<HomepageConfiguration | null>(null);
  const [publishedAt, setPublishedAt] = useState<string | null>(null);
  const [products, setProducts] = useState<StoreProduct[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [saving, setSaving] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [newType, setNewType] = useState<HomepageSectionType>("product_collection");

  const hasChanges = useMemo(
    () => savedDraft === null || JSON.stringify(configuration) !== JSON.stringify(savedDraft),
    [configuration, savedDraft],
  );

  useEffect(() => {
    Promise.all([
      fetch("/api/admin/homepage", { cache: "no-store" }),
      fetch("/api/products?limit=100", { cache: "no-store" }),
    ])
      .then(async ([homepageResponse, productsResponse]) => {
        if (!homepageResponse.ok) {
          throw new Error(homepageResponse.status === 403
            ? "Nuk ke të drejta administratori për të redaktuar faqen."
            : "Drafti i faqes nuk u ngarkua.");
        }
        if (!productsResponse.ok) throw new Error("Katalogu nuk u ngarkua; provo përsëri.");
        const homepage = await homepageResponse.json() as HomepageAdminResponse;
        const productData: unknown = await productsResponse.json();
        if (!Array.isArray(productData) || !productData.every(isStoreProduct)) {
          throw new Error("Katalogu ktheu të dhëna të pavlefshme.");
        }
        const draft = homepage.draft && isHomepageConfiguration(homepage.draft)
          ? normalizeConfiguration(homepage.draft)
          : null;
        const baseline = draft ?? (homepage.published && isHomepageConfiguration(homepage.published)
          ? normalizeConfiguration(homepage.published)
          : null);
        setConfiguration(baseline ?? structuredClone(defaultHomepageConfiguration));
        setSavedDraft(draft);
        setPublishedAt(homepage.publishedAt);
        setProducts(productData);
      })
      .catch((cause) => setLoadError(cause instanceof Error ? cause.message : "Gabim gjatë ngarkimit."))
      .finally(() => setLoading(false));
  }, []);

  function updateSection(index: number, update: Partial<HomepageSection>) {
    setConfiguration((current) => ({
      ...current,
      sections: current.sections.map((section, sectionIndex) =>
        sectionIndex === index ? { ...section, ...update } : section),
    }));
  }

  function moveSection(index: number, direction: -1 | 1) {
    setConfiguration((current) => {
      const target = index + direction;
      if (target < 0 || target >= current.sections.length) return current;
      const sections = [...current.sections];
      [sections[index], sections[target]] = [sections[target], sections[index]];
      return { ...current, sections };
    });
  }

  function addSection() {
    if (configuration.sections.length >= 20) {
      setError("Faqja mund të ketë deri në 20 seksione.");
      return;
    }
    setConfiguration((current) => ({
      ...current,
      sections: [...current.sections, newSection(newType)],
    }));
    setNotice("");
    setError("");
  }

  function setProductsForSection(index: number, selected: string[]) {
    updateSection(index, { productIds: selected.slice(0, 8) });
  }

  function setCategoriesForSection(index: number, selected: string[]) {
    updateSection(index, { categories: selected.slice(0, 8) });
  }

  function updateSectionItem(index: number, itemIndex: number, update: Partial<NonNullable<HomepageSection["items"]>[number]>) {
    setConfiguration((current) => ({
      ...current,
      sections: current.sections.map((section, sectionIndex) => {
        if (sectionIndex !== index) return section;
        const items = [...(section.items ?? [])];
        items[itemIndex] = { ...items[itemIndex], ...update };
        return { ...section, items };
      }),
    }));
  }

  function addSectionItem(index: number) {
    const items = configuration.sections[index].items ?? [];
    if (items.length >= 8) {
      setError("Seksioni mund të ketë deri në 8 pika ose hapa.");
      return;
    }
    updateSection(index, { items: [...items, { title: "", description: "" }] });
  }

  function removeSectionItem(index: number, itemIndex: number) {
    setConfiguration((current) => ({
      ...current,
      sections: current.sections.map((section, sectionIndex) =>
        sectionIndex === index
          ? { ...section, items: (section.items ?? []).filter((_, currentIndex) => currentIndex !== itemIndex) }
          : section),
    }));
  }

  async function saveDraft(): Promise<boolean> {
    const draftToSave = structuredClone(configuration);
    if (draftToSave.sections.length === 0 || !draftToSave.sections.some((section) => section.enabled)) {
      setError("Lë të paktën një seksion aktiv përpara ruajtjes.");
      return false;
    }
    if (draftToSave.sections.some((section) =>
      !section.title.trim() ||
      section.items?.some((item) => !item.title.trim()) ||
      (section.cta.href !== "" &&
        (!section.cta.href.startsWith("/") || section.cta.href.startsWith("//"))))) {
      setError("Plotëso titujt dhe përdor vetëm adresa të brendshme që fillojnë me /.");
      return false;
    }
    setSaving(true);
    setError("");
    setNotice("");
    try {
      const response = await fetch("/api/admin/homepage/draft", {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(draftToSave),
      });
      if (!response.ok) {
        setError(response.status === 403
          ? "Nuk ke të drejta administratori për të ruajtur draftin."
          : response.status === 400
            ? "Kontrollo titujt, lidhjet dhe zgjedhjet e seksioneve."
            : "Drafti nuk u ruajt. Provo përsëri.");
        return false;
      }
      const result: unknown = await response.json();
      if (!result || typeof result !== "object" || !isHomepageConfiguration((result as { draft?: unknown }).draft)) {
        setError("Shërbimi ruajti draftin, por përgjigjja ishte e pavlefshme. Rifresko faqen.");
        return false;
      }
      const draft = normalizeConfiguration((result as { draft: HomepageConfiguration }).draft);
      setConfiguration((current) =>
        JSON.stringify(current) === JSON.stringify(draftToSave) ? draft : current);
      setSavedDraft(draft);
      setNotice("Drafti u ruajt. Vizitorët ende shohin versionin e publikuar.");
      return true;
    } catch {
      setError("Lidhja dështoi. Drafti nuk u ruajt.");
      return false;
    } finally {
      setSaving(false);
    }
  }

  async function previewDraft() {
    const previewWindow = window.open("about:blank", "_blank");
    setPreviewing(true);
    const saved = await saveDraft();
    if (previewWindow) {
      if (saved) previewWindow.location.href = "/preview/landing";
      else previewWindow.close();
    } else if (saved) {
      router.push("/preview/landing");
    }
    setPreviewing(false);
  }

  async function publishDraft() {
    setPublishing(true);
    setError("");
    setNotice("");
    try {
      if (!(await saveDraft())) return;
      const response = await fetch("/api/admin/homepage/publish", { method: "POST" });
      if (!response.ok) {
        setError(response.status === 403
          ? "Nuk ke të drejta administratori për ta publikuar."
          : "Drafti u ruajt, por publikimi dështoi. Provo përsëri.");
        return;
      }
      const result = await response.json() as { publishedAt?: string };
      setPublishedAt(result.publishedAt ?? new Date().toISOString());
      setNotice("Faqja e re është publikuar.");
    } catch {
      setError("Lidhja dështoi. Drafti mbetet i ruajtur, por publikimi nuk u konfirmua.");
    } finally {
      setPublishing(false);
    }
  }

  if (loading) {
    return <main className="auth-page"><section className="landing-editor-shell"><p role="status">Po ngarkojmë redaktorin…</p></section></main>;
  }
  if (loadError) {
    return <main className="auth-page"><section className="landing-editor-shell">
      <p className="form-error" role="alert">{loadError}</p>
      <Link className="outline-button" href="/admin">Kthehu te administrimi</Link>
    </section></main>;
  }

  return (
    <main className="auth-page">
      <section className="landing-editor-shell">
        <header className="landing-editor-header">
          <div>
            <Link className="landing-back-link" href="/admin">← Administrimi</Link>
            <h1>Faqja kryesore</h1>
            <p>Ndrysho seksionet, renditjen dhe produktet. Drafti nuk bëhet publik derisa ta publikosh.</p>
          </div>
          <div className="landing-publish-status">
            <span className={`landing-status-dot ${publishedAt ? "is-live" : ""}`} />
            <span>{publishedAt ? "Version i publikuar ekziston" : "Ende nuk ka version të publikuar"}</span>
          </div>
        </header>

        {error && <p className="form-error landing-editor-message" role="alert">{error}</p>}
        {notice && <p className="landing-editor-notice" role="status">{notice}</p>}

        <div className="landing-editor-toolbar">
          <p>{hasChanges
            ? savedDraft ? "Ka ndryshime të paruajtura." : publishedAt ? "Po përgatit një draft nga versioni i publikuar." : "Modeli fillestar nuk është ruajtur ende."
            : "Drafti është ruajtur."}</p>
          <div className="landing-editor-actions">
            <button className="outline-button" type="button" disabled={saving || previewing} onClick={() => void previewDraft()}>
              {previewing ? "Po hapim pamjen…" : "Pamje paraprake"}
            </button>
            <button className="outline-button" type="button" disabled={saving || publishing || !hasChanges} onClick={() => void saveDraft()}>
              {saving ? "Po ruajmë…" : "Ruaj draftin"}
            </button>
            <button className="button" type="button" disabled={saving || publishing} onClick={() => void publishDraft()}>
              {publishing ? "Po publikohet…" : "Publiko"}
            </button>
          </div>
        </div>

        <fieldset className="landing-editor-fields" disabled={saving || publishing} aria-label="Përmbajtja e faqes kryesore">
        <ol className="landing-section-list" aria-label="Seksionet e faqes kryesore">
          {configuration.sections.map((section, index) => (
            <li className={`landing-section-item ${section.enabled ? "" : "is-disabled"}`} key={section.id}>
              <div className="landing-section-topline">
                <div className="landing-section-identity">
                  <span className="landing-section-grip" aria-hidden="true">⠿</span>
                  <span>{sectionTypeLabels[section.type]}</span>
                  <span className="landing-section-state">{section.enabled ? "Aktiv" : "Fshehur"}</span>
                </div>
                <div className="landing-section-controls">
                  <button type="button" aria-label={`Lëviz ${section.title} lart`} disabled={index === 0} onClick={() => moveSection(index, -1)}>↑</button>
                  <button type="button" aria-label={`Lëviz ${section.title} poshtë`} disabled={index === configuration.sections.length - 1} onClick={() => moveSection(index, 1)}>↓</button>
                  <button type="button" aria-pressed={section.enabled} onClick={() => updateSection(index, { enabled: !section.enabled })}>
                    {section.enabled ? "Fshih" : "Shfaq"}
                  </button>
                  <button type="button" aria-label={`Hiq seksionin ${section.title}`} onClick={() =>
                    setConfiguration((current) => ({
                      ...current,
                      sections: current.sections.filter((_, sectionIndex) => sectionIndex !== index),
                    }))}>Hiq</button>
                </div>
              </div>

              <div className="landing-section-fields">
                <label className="landing-field">
                  <span>Titulli</span>
                  <input value={section.title} maxLength={160} onChange={(event) => updateSection(index, { title: event.target.value })} />
                </label>
                <label className="landing-field">
                  <span>Përshkrimi</span>
                  <textarea value={section.description} maxLength={1200} rows={2} onChange={(event) => updateSection(index, { description: event.target.value })} />
                </label>

                {(section.type === "hero" || section.type === "product_collection") && (
                  <label className="landing-field landing-product-picker">
                    <span>Produktet e paraqitura <small>(deri në 8; lëre bosh për përzgjedhje automatike)</small></span>
                    <select
                      multiple
                      size={Math.min(5, Math.max(products.length, 2))}
                      value={section.productIds}
                      onChange={(event) => setProductsForSection(index, Array.from(event.currentTarget.selectedOptions, (option) => option.value))}
                    >
                      {products.map((product) => (
                        <option key={product.id} value={product.id}>{product.name} · {product.merchantName}</option>
                      ))}
                    </select>
                  </label>
                )}
                {section.type === "category_products" && (
                  <label className="landing-field">
                    <span>Kategoria</span>
                    <select value={section.category} onChange={(event) => updateSection(index, { category: event.target.value })}>
                      {categoryOptions.map(({ path }) => <option value={path} key={path}>{path}</option>)}
                    </select>
                  </label>
                )}
                {(section.type === "category_links" || section.type === "category_campaigns") && (
                  <fieldset className="landing-field landing-category-picker">
                    <legend>Kategoritë që shfaqen <small>(deri në 8)</small></legend>
                    <div>
                      {categoryTree.map(({ name }) => (
                        <label key={name}>
                          <input
                            type="checkbox"
                            checked={section.categories.includes(name)}
                            disabled={!section.categories.includes(name) && section.categories.length >= 8}
                            onChange={(event) => setCategoriesForSection(index, event.target.checked
                              ? [...section.categories, name]
                              : section.categories.filter((category) => category !== name))}
                          />
                          {name}
                        </label>
                      ))}
                    </div>
                  </fieldset>
                )}
                {(section.type === "trust_points" || section.type === "shopping_guide") && (
                  <fieldset className="landing-field landing-item-editor">
                    <legend>{section.type === "trust_points" ? "Pikat" : "Hapat"}</legend>
                    {section.items?.map((item, itemIndex) => (
                      <div className="landing-item-row" key={`${section.id}-item-${itemIndex}`}>
                        <label className="landing-field">
                          <span>Titulli</span>
                          <input value={item.title} maxLength={160} onChange={(event) =>
                            updateSectionItem(index, itemIndex, { title: event.target.value })} />
                        </label>
                        <label className="landing-field">
                          <span>Përshkrimi</span>
                          <input value={item.description} maxLength={500} onChange={(event) =>
                            updateSectionItem(index, itemIndex, { description: event.target.value })} />
                        </label>
                        <button className="text-button" type="button" onClick={() => removeSectionItem(index, itemIndex)}>Hiq</button>
                      </div>
                    ))}
                    <button className="text-button" type="button" disabled={(section.items?.length ?? 0) >= 8} onClick={() => addSectionItem(index)}>
                      Shto pikë
                    </button>
                  </fieldset>
                )}
                {section.type === "product_discovery" && (
                  <div className="landing-cta-fields">
                    <label className="landing-field">
                      <span>Titulli i rekomandimeve</span>
                      <input value={section.items?.[0]?.title ?? ""} maxLength={160} onChange={(event) =>
                        updateSection(index, { items: [{ title: event.target.value, description: section.items?.[0]?.description ?? "" }] })} />
                    </label>
                    <label className="landing-field">
                      <span>Përshkrimi i rekomandimeve</span>
                      <input value={section.items?.[0]?.description ?? ""} maxLength={500} onChange={(event) =>
                        updateSection(index, { items: [{ title: section.items?.[0]?.title ?? "", description: event.target.value }] })} />
                    </label>
                  </div>
                )}
                {(section.type === "hero" || section.type === "product_collection" ||
                  section.type === "category_products" || section.type === "promo_banner" ||
                  section.type === "popular_products" || section.type === "shopping_guide") && (
                  <div className="landing-cta-fields">
                    <label className="landing-field">
                      <span>Teksti i lidhjes</span>
                      <input value={section.cta.label} maxLength={80} onChange={(event) =>
                        updateSection(index, { cta: { ...section.cta, label: event.target.value } })} />
                    </label>
                    <label className="landing-field">
                      <span>Adresa e brendshme</span>
                      <input value={section.cta.href} maxLength={300} placeholder="/search" onChange={(event) =>
                        updateSection(index, { cta: { ...section.cta, href: event.target.value } })} />
                    </label>
                  </div>
                )}
              </div>
            </li>
          ))}
        </ol>

        <div className="landing-add-section">
          <label className="landing-field">
            <span>Shto seksion</span>
            <select value={newType} onChange={(event) => setNewType(event.target.value as HomepageSectionType)}>
              {homepageSectionTypes.map((type) => <option value={type} key={type}>{sectionTypeLabels[type]}</option>)}
            </select>
          </label>
          <button className="outline-button" type="button" onClick={addSection}>Shto në fund</button>
        </div>
        </fieldset>
        <p className="landing-editor-footnote">Produktet merren nga katalogu aktiv. Ndryshimi i emrit, çmimit ose stokut bëhet te listimi i produktit, jo këtu.</p>
      </section>
    </main>
  );
}
