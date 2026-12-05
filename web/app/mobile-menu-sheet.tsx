"use client";

import Link from "next/link";
import { useEffect, useRef } from "react";
import { ChevronDown, Heart, PackageSearch, Store, TicketPercent, UserRound } from "@/components/icons";
import { Sheet } from "@/components/ui/sheet";
import { categoryHref, type CategoryNode } from "./category-tree";
import InstallAppButton from "./install-app";
import { MenuButton } from "./mobile-menu";
import styles from "./mobile-menu.module.css";

/** The mobile menu drawer; loaded on first tap by MobileMenu. */
export default function MobileMenuSheet({ tree, hasOffers = false, open, onOpenChange }: {
  tree: CategoryNode[];
  hasOffers?: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const setOpen = onOpenChange;
  const close = () => setOpen(false);
  // The button that first opened the menu was replaced by this one, so the
  // dialog cannot return focus to it by itself: bring focus back here.
  const trigger = useRef<HTMLButtonElement>(null);
  const wasOpen = useRef(open);
  useEffect(() => {
    if (wasOpen.current && !open) trigger.current?.focus({ preventScroll: true });
    wasOpen.current = open;
  }, [open]);

  return (
    <Sheet
      open={open}
      onOpenChange={setOpen}
      side="left"
      title="Menyja"
      trigger={<MenuButton ref={trigger} />}
    >
      <nav aria-label="Navigimi për celular" className={styles.nav}>
        <div className={styles.quickLinks}>
          {[
            { href: "/account", label: "Llogaria", icon: UserRound },
            { href: "/account#te-ruajtura", label: "Të ruajturat", icon: Heart },
            { href: "/orders/track", label: "Gjurmo porosinë", icon: PackageSearch },
            { href: "/merchants", label: "Dyqanet", icon: Store },
            ...(hasOffers ? [{ href: "/oferta", label: "Oferta", icon: TicketPercent }] : []),
          ].map(({ href, label, icon: Icon }) => (
            <Link
              key={href}
              href={href}
              onClick={close}
              className={styles.quickLink}
            >
              <Icon className={styles.quickIcon} aria-hidden="true" />
              {label}
            </Link>
          ))}
          <InstallAppButton className={styles.quickLink} iconClassName={styles.quickIcon} />
        </div>
        <p className={styles.sectionTitle}>Kategoritë</p>
        {/* One department open at a time: <details> sharing a name form an exclusive accordion. */}
        <div>
          {tree.map((department) => (
            <details key={department.name} name="mobile-menu-departments" className={`${styles.department} group`}>
              <summary className={styles.summary}>
                {department.name}
                <ChevronDown className={styles.chevron} aria-hidden="true" />
              </summary>
              <div className={styles.departmentBody}>
                <Link
                  href={categoryHref(department.name)}
                  onClick={close}
                  className={styles.allLink}
                >
                  Të gjitha në {department.name}
                </Link>
                <ul>
                  {department.children?.map((category) => {
                    const path = `${department.name} > ${category.name}`;
                    return (
                      <li key={path}>
                        <Link href={categoryHref(path)} onClick={close} className={styles.categoryLink}>
                          {category.name}
                        </Link>
                      </li>
                    );
                  })}
                </ul>
              </div>
            </details>
          ))}
        </div>
        <div className={styles.footerLinks}>
          <Link href="/search" onClick={close} className={styles.footerLink}>Të gjitha produktet</Link>
          <Link href="/seller" onClick={close} className={styles.allLink}>Shit në Pantreg</Link>
        </div>
      </nav>
    </Sheet>
  );
}
