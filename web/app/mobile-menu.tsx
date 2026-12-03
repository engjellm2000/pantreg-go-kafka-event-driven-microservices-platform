"use client";

import Link from "next/link";
import { useState } from "react";
import { ChevronDown, Heart, Menu, PackageSearch, Store, UserRound } from "@/components/icons";
import { Sheet } from "@/components/ui/sheet";
import { categoryHref, categoryTree } from "./category-tree";
import styles from "./mobile-menu.module.css";

export default function MobileMenu() {
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);

  return (
    <Sheet
      open={open}
      onOpenChange={setOpen}
      side="left"
      title="Menyja"
      trigger={
        <button
          type="button"
          className={styles.trigger}
          aria-label="Hap menynë"
        >
          <Menu className={styles.triggerIcon} aria-hidden="true" />
        </button>
      }
    >
      <nav aria-label="Navigimi për celular" className={styles.nav}>
        <div className={styles.quickLinks}>
          {[
            { href: "/account", label: "Llogaria", icon: UserRound },
            { href: "/account#te-ruajtura", label: "Të ruajturat", icon: Heart },
            { href: "/orders/track", label: "Gjurmo porosinë", icon: PackageSearch },
            { href: "/merchants", label: "Dyqanet", icon: Store },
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
        </div>
        <p className={styles.sectionTitle}>Kategoritë</p>
        {/* One department open at a time: <details> sharing a name form an exclusive accordion. */}
        <div>
          {categoryTree.map((department) => (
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
          <Link href="/seller" onClick={close} className={styles.allLink}>Shit në ShopClass</Link>
        </div>
      </nav>
    </Sheet>
  );
}
