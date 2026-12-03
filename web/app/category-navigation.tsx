"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronRight, Menu } from "@/components/icons";
import { cn } from "@/lib/cn";
import { categoryHref, categoryTree } from "./category-tree";
import styles from "./category-navigation.module.css";

export default function CategoryNavigation() {
  const [isOpen, setIsOpen] = useState(false);
  const [activeDepartment, setActiveDepartment] = useState(categoryTree[0]);
  const navigationRef = useRef<HTMLElement>(null);
  const closeTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  function cancelClose() {
    if (closeTimer.current) {
      clearTimeout(closeTimer.current);
      closeTimer.current = null;
    }
  }

  function closeMenu() {
    cancelClose();
    setIsOpen(false);
  }

  function scheduleClose() {
    cancelClose();
    closeTimer.current = setTimeout(() => setIsOpen(false), 160);
  }

  useEffect(() => () => {
    if (closeTimer.current) clearTimeout(closeTimer.current);
  }, []);

  useEffect(() => {
    if (!isOpen) return;
    function handleOutsidePointerDown(event: PointerEvent) {
      if (!navigationRef.current?.contains(event.target as Node)) setIsOpen(false);
    }
    document.addEventListener("pointerdown", handleOutsidePointerDown);
    return () => document.removeEventListener("pointerdown", handleOutsidePointerDown);
  }, [isOpen]);

  return (
    <nav
      className={styles.nav}
      aria-label="Kategoritë"
      ref={navigationRef}
      onKeyDown={(event) => {
        if (event.key === "Escape" && isOpen) {
          closeMenu();
          event.currentTarget.querySelector<HTMLButtonElement>("[data-category-trigger]")?.focus();
        }
      }}
    >
      <div
        onPointerEnter={(event) => {
          if (event.pointerType !== "touch") {
            cancelClose();
            setIsOpen(true);
          }
        }}
        onPointerLeave={(event) => {
          if (event.pointerType !== "touch") scheduleClose();
        }}
        onFocusCapture={() => {
          cancelClose();
          setIsOpen(true);
        }}
        onBlurCapture={(event) => {
          if (!event.currentTarget.contains(event.relatedTarget as Node | null)) closeMenu();
        }}
      >
        <button
          data-category-trigger
          className={styles.trigger}
          type="button"
          aria-expanded={isOpen}
          aria-controls="category-mega-panel"
          onClick={() => {
            if (isOpen) {
              closeMenu();
              return;
            }
            cancelClose();
            setIsOpen(true);
          }}
        >
          <Menu className={styles.icon} aria-hidden="true" />
          Të gjitha kategoritë
          <ChevronDown className={cn(styles.chevron, isOpen && styles.chevronOpen)} aria-hidden="true" />
        </button>
        <div
          className={styles.popover}
          id="category-mega-panel"
          hidden={!isOpen}
          onPointerEnter={cancelClose}
          onPointerLeave={(event) => {
            if (event.pointerType !== "touch") scheduleClose();
          }}
        >
          {/* Rendered only while open: the panel is large and every page would otherwise ship it hidden. */}
          {isOpen && <div className={styles.panel}>
            <div className={styles.departments}>
              <p className={styles.departmentsTitle}>Departamentet</p>
              <ul>
                {categoryTree.map((department) => {
                  const current = department.name === activeDepartment.name;
                  return (
                    <li key={department.name}>
                      <Link
                        className={cn(styles.department, current ? styles.departmentCurrent : styles.departmentIdle)}
                        aria-current={current ? "true" : undefined}
                        href={categoryHref(department.name)}
                        onPointerEnter={(event) => {
                          if (event.pointerType !== "touch") setActiveDepartment(department);
                        }}
                        onFocus={() => setActiveDepartment(department)}
                      >
                        {department.name}
                        <ChevronRight className={styles.departmentArrow} aria-hidden="true" />
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </div>
            <div className={styles.detail}>
              <div className={styles.detailHeader}>
                <h2 className={styles.detailTitle}>{activeDepartment.name}</h2>
                <Link className={styles.seeAll} href={categoryHref(activeDepartment.name)}>
                  Shiko të gjitha <ChevronRight className={styles.icon} aria-hidden="true" />
                </Link>
              </div>
              <div className={styles.categories}>
                {activeDepartment.children?.map((category) => {
                  const categoryPath = `${activeDepartment.name} > ${category.name}`;
                  return (
                    <section key={categoryPath}>
                      <h3 className={styles.categoryTitle}>
                        <Link className={styles.categoryLink} href={categoryHref(categoryPath)}>{category.name}</Link>
                      </h3>
                      {category.children && (
                        <ul className={styles.subcategories}>
                          {category.children.map((subcategory) => {
                            const subcategoryPath = `${categoryPath} > ${subcategory.name}`;
                            return (
                              <li key={subcategoryPath}>
                                <Link className={styles.subcategoryLink} href={categoryHref(subcategoryPath)}>{subcategory.name}</Link>
                              </li>
                            );
                          })}
                        </ul>
                      )}
                    </section>
                  );
                })}
              </div>
              <div className={styles.footerLinks}>
                <Link className={styles.footerLink} href="/search">Shfleto katalogun</Link>
                <Link className={styles.footerLink} href="/merchants">Lista e dyqaneve</Link>
                <Link className={styles.footerLink} href="/seller">Apliko si shitës</Link>
              </div>
            </div>
          </div>}
        </div>
      </div>
    </nav>
  );
}
