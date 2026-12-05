import { cache } from "react";
import { categoryTree, stockedCategoryTree, type CategoryNode } from "./category-tree";
import { loadSearchResults } from "./search-data";

/**
 * The departments and subcategories that have products right now, for the
 * header, menus and home tiles. Cached for a minute like category pages; when
 * Search is down or the catalogue is empty, the full tree is shown instead.
 */
export const loadCategoryTree = cache(async (): Promise<CategoryNode[]> => {
  const data = await loadCatalogSummary();
  if (!data || data.total === 0) return categoryTree;
  const tree = stockedCategoryTree(data.facets.categories);
  return tree.length > 0 ? tree : categoryTree;
});

/** How many listings are on offer, so "Oferta" is linked only when it has some. */
export const loadOfferCount = cache(async (): Promise<number> => (await loadCatalogSummary())?.facets.onSale ?? 0);

// One search call answers both: its facets count categories and offers.
const loadCatalogSummary = cache(async () =>
  (await loadSearchResults(new URLSearchParams({ q: "", limit: "1", offset: "0" }), { revalidate: 60 })).data);

/** Every category path in a tree ("Teknologji", "Teknologji > Telefona", …). */
export function categoryPaths(tree: CategoryNode[], parent = ""): Set<string> {
  const paths = new Set<string>();
  for (const node of tree) {
    const path = parent ? `${parent} > ${node.name}` : node.name;
    paths.add(path);
    for (const child of categoryPaths(node.children ?? [], path)) paths.add(child);
  }
  return paths;
}
