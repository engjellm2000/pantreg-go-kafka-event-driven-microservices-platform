export type CategoryNode = {
  name: string;
  children?: CategoryNode[];
};

export type CategoryFacet = {
  value: string;
  count: number;
};

export type CategoryPathOption = {
  path: string;
  name: string;
  parentPath: string;
  depth: number;
  count: number;
};

export const categoryTree: CategoryNode[] = [
  {
    name: "Teknologji",
    children: [
      { name: "Telefona", children: [{ name: "iPhone" }, { name: "Android" }] },
      { name: "Kompjuterë", children: [{ name: "Laptopë" }, { name: "Desktopë" }] },
      { name: "Tableta", children: [{ name: "iPad" }, { name: "Tableta të tjera" }] },
      { name: "Monitorë", children: [{ name: "Monitorë profesionalë" }, { name: "Monitorë standardë" }] },
      { name: "Audio & video", children: [{ name: "Kufje" }, { name: "Altoparlantë" }, { name: "Televizorë" }, { name: "Pajisje streaming" }] },
      { name: "Pajisje të veshshme", children: [{ name: "Ora inteligjente" }, { name: "Byzylykë fitnesi" }] },
      { name: "Aksesorë", children: [{ name: "Karikues & kabllo" }, { name: "Mbrojtëse" }, { name: "Periferikë" }] },
    ],
  },
  {
    name: "Bukuri & kujdes",
    children: [
      { name: "Parfume", children: [{ name: "Parfume orientale" }, { name: "Parfume për femra" }, { name: "Parfume për meshkuj" }] },
      { name: "Kujdes për lëkurën", children: [{ name: "Fytyrë" }, { name: "Trup" }] },
      { name: "Make-up", children: [{ name: "Fytyrë" }, { name: "Sy" }, { name: "Buzë" }] },
      { name: "Kujdes për flokët", children: [{ name: "Shampo & balsam" }, { name: "Stilim flokësh" }] },
      { name: "Kujdes personal", children: [{ name: "Higjienë" }, { name: "Kujdes oral" }] },
    ],
  },
  {
    name: "Modë",
    children: [
      { name: "Veshje", children: [{ name: "Femra" }, { name: "Meshkuj" }, { name: "Fëmijë" }] },
      { name: "Këpucë", children: [{ name: "Femra" }, { name: "Meshkuj" }, { name: "Sport" }] },
      { name: "Çanta", children: [{ name: "Çanta dore" }, { name: "Çanta shpine" }] },
      { name: "Aksesorë mode", children: [{ name: "Ora" }, { name: "Bizhuteri" }, { name: "Syze" }] },
    ],
  },
  {
    name: "Shtëpi & kuzhinë",
    children: [
      { name: "Mobilje", children: [{ name: "Dhomë ndenjeje" }, { name: "Dhomë gjumi" }] },
      { name: "Kuzhinë", children: [{ name: "Enë gatimi" }, { name: "Pajisje kuzhine" }] },
      { name: "Dekor", children: [{ name: "Ndriçim" }, { name: "Dekor shtëpie" }] },
      { name: "Tekstile shtëpie", children: [{ name: "Shtroja" }, { name: "Peshqirë" }] },
      { name: "Organizim", children: [{ name: "Ruajtje" }, { name: "Pastrimi" }] },
    ],
  },
  {
    name: "Sport & outdoor",
    children: [
      { name: "Fitnes", children: [{ name: "Pajisje fitnesi" }, { name: "Veshje sportive" }] },
      { name: "Vrapim", children: [{ name: "Këpucë vrapimi" }, { name: "Aksesorë vrapimi" }] },
      { name: "Kamping & ecje", children: [{ name: "Kamping" }, { name: "Hiking" }] },
      { name: "Sport ekipor", children: [{ name: "Futboll" }, { name: "Basketboll" }] },
    ],
  },
  {
    name: "Fëmijë & bebe",
    children: [
      { name: "Lodra", children: [{ name: "Lodra edukative" }, { name: "Lodra kreative" }] },
      { name: "Bebe", children: [{ name: "Ushqyerje" }, { name: "Kujdes për bebe" }] },
      { name: "Veshje për fëmijë", children: [{ name: "Veshje bebe" }, { name: "Këpucë fëmijësh" }] },
    ],
  },
  {
    name: "Libra & zyra",
    children: [
      { name: "Libra", children: [{ name: "Letërsi" }, { name: "Edukim" }] },
      { name: "Kancelari", children: [{ name: "Shkrimi" }, { name: "Materiale shkollore" }] },
      { name: "Pajisje zyre", children: [{ name: "Organizim zyre" }, { name: "Printerë" }] },
    ],
  },
  {
    name: "Ushqim & pije",
    children: [
      { name: "Kafe & çaj", children: [{ name: "Kafe" }, { name: "Çaj" }] },
      { name: "Ushqime", children: [{ name: "Ëmbëlsira" }, { name: "Produkte të paketuara" }] },
      { name: "Pije", children: [{ name: "Pije joalkoolike" }, { name: "Pije energjike" }] },
    ],
  },
];

export function categorySegments(path: string): string[] {
  return path.split(">").map((segment) => segment.trim()).filter(Boolean);
}

export function categoryPathMatches(productPath: string, selectedPath: string): boolean {
  const product = productPath.trim();
  const selected = selectedPath.trim();
  return Boolean(selected) && (product === selected || product.startsWith(`${selected} > `));
}

export function categoryPath(segments: string[]): string {
  return segments.join(" > ");
}

/** URL slug for one category name: "Fëmijë & bebe" -> "femije-bebe". */
export function categorySlug(name: string): string {
  return name
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLocaleLowerCase("sq")
    .replace(/&/g, " ")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}

/**
 * Category pages live at path URLs (/c/teknologji/telefona) so they can be
 * cached; refined views (brand, price, sort, page) stay on /search. Paths
 * outside the taxonomy fall back to the search filter.
 */
export function categoryHref(path: string): string {
  const segments = categorySegments(path);
  if (segments.length === 0) return "/search";
  if (categoryPathFromSlugs(segments.map(categorySlug)) !== categoryPath(segments)) {
    return `/search?category=${encodeURIComponent(path)}`;
  }
  return `/c/${segments.map(categorySlug).join("/")}`;
}

/** Resolves /c/<slug>/<slug> back to a taxonomy path, or null when unknown. */
export function categoryPathFromSlugs(slugs: string[], nodes: CategoryNode[] = categoryTree): string | null {
  const names: string[] = [];
  let level: CategoryNode[] | undefined = nodes;
  for (const slug of slugs) {
    const node: CategoryNode | undefined = level?.find((candidate) => categorySlug(candidate.name) === slug);
    if (!node) return null;
    names.push(node.name);
    level = node.children;
  }
  return names.length ? categoryPath(names) : null;
}

export function flattenCategoryTree(
  nodes: CategoryNode[] = categoryTree,
  parents: string[] = [],
): CategoryPathOption[] {
  return nodes.flatMap((node) => {
    const segments = [...parents, node.name];
    const path = categoryPath(segments);
    const current: CategoryPathOption = {
      path,
      name: node.name,
      parentPath: categoryPath(parents),
      depth: parents.length,
      count: 0,
    };
    return [current, ...(node.children ? flattenCategoryTree(node.children, segments) : [])];
  });
}

export function categoryOptionsFromFacets(facets: CategoryFacet[]): CategoryPathOption[] {
  const options = flattenCategoryTree();
  const knownPaths = new Set(options.map((option) => option.path));
  const extraPaths = new Set<string>();

  for (const facet of facets) {
    const segments = categorySegments(facet.value);
    for (let length = 1; length <= segments.length; length += 1) {
      const path = categoryPath(segments.slice(0, length));
      if (!knownPaths.has(path)) extraPaths.add(path);
    }
  }

  for (const path of [...extraPaths].sort((left, right) => left.localeCompare(right, "sq"))) {
    const segments = categorySegments(path);
    options.push({
      path,
      name: segments[segments.length - 1],
      parentPath: categoryPath(segments.slice(0, -1)),
      depth: segments.length - 1,
      count: 0,
    });
  }

  return options.map((option) => ({
    ...option,
    count: facets.reduce((total, facet) =>
      categoryPathMatches(facet.value, option.path) ? total + facet.count : total, 0),
  }));
}

export function categoryProductCount(products: { category: string }[], path: string): number {
  return products.reduce((count, product) =>
    categoryPathMatches(product.category, path) ? count + 1 : count, 0);
}

export function leafCategoryOptions(): CategoryPathOption[] {
  const parentsWithChildren = new Set(flattenCategoryTree()
    .filter((option) => option.depth > 0)
    .map((option) => option.parentPath));
  return flattenCategoryTree().filter((option) => !parentsWithChildren.has(option.path));
}

/**
 * The tree cut down to categories that hold at least one product, so menus
 * and tiles never lead to an empty page. facets are Search's category counts.
 */
export function stockedCategoryTree(facets: CategoryFacet[], tree: CategoryNode[] = categoryTree): CategoryNode[] {
  const counts = new Map(categoryOptionsFromFacets(facets).map((option) => [option.path, option.count]));
  const prune = (nodes: CategoryNode[], parent: string[]): CategoryNode[] => nodes.flatMap((node) => {
    const segments = [...parent, node.name];
    if (!counts.get(categoryPath(segments))) return [];
    return [node.children ? { ...node, children: prune(node.children, segments) } : node];
  });
  return prune(tree, []);
}
