import type { Metadata } from "next";
import type { ReactNode } from "react";

// The page is a client component, so its tab title comes from here: the same
// short order number its heading shows.
export async function generateMetadata({ params }: { params: Promise<{ id: string }> }): Promise<Metadata> {
  const { id } = await params;
  // absolute: the account layout's own title stops the root "%s | Pantreg" template here.
  return { title: { absolute: `Porosia #${id.slice(0, 8).toUpperCase()} | Pantreg` } };
}

export default function OrderLayout({ children }: { children: ReactNode }) {
  return children;
}
