"use client";

import dynamic from "next/dynamic";
import { forwardRef, useState, type ComponentPropsWithoutRef } from "react";
import { Menu } from "@/components/icons";
import type { CategoryNode } from "./category-tree";
import styles from "./mobile-menu.module.css";

/** The header's menu button; the drawer itself is MobileMenuSheet. */
export const MenuButton = forwardRef<HTMLButtonElement, ComponentPropsWithoutRef<"button">>(function MenuButton(props, ref) {
  return (
    <button ref={ref} type="button" className={styles.trigger} aria-label="Hap menynë" {...props}>
      <Menu className={styles.triggerIcon} aria-hidden="true" />
    </button>
  );
});

const loadSheet = () => import("./mobile-menu-sheet");
// While the drawer's code arrives, the same button stays in place.
const MobileMenuSheet = dynamic(loadSheet, { ssr: false, loading: () => <MenuButton aria-busy="true" /> });

/**
 * The mobile menu. Only its button ships with every page; the drawer (links,
 * categories) downloads when the shopper first reaches for it and opens at once.
 */
export default function MobileMenu({ tree, hasOffers = false }: { tree: CategoryNode[]; hasOffers?: boolean }) {
  const [wanted, setWanted] = useState(false);
  const [open, setOpen] = useState(false);
  if (!wanted) {
    return (
      <MenuButton
        onPointerEnter={() => void loadSheet()}
        onFocus={() => void loadSheet()}
        onClick={() => { setWanted(true); setOpen(true); }}
      />
    );
  }
  return <MobileMenuSheet tree={tree} hasOffers={hasOffers} open={open} onOpenChange={setOpen} />;
}
