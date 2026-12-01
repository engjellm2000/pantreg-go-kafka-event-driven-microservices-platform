"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { categoryHref, categoryTree } from "./category-tree";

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
      className="site-nav"
      aria-label="Navigimi kryesor"
      ref={navigationRef}
      onKeyDown={(event) => {
        if (event.key === "Escape" && isOpen) {
          closeMenu();
          event.currentTarget.querySelector<HTMLButtonElement>(".category-nav-trigger")?.focus();
        }
      }}
    >
      <div
        className="category-nav"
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
          className="category-nav-trigger"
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
          Kategoritë <span aria-hidden="true">{isOpen ? "−" : "+"}</span>
        </button>
        <div
          className="category-mega-panel"
          id="category-mega-panel"
          hidden={!isOpen}
          onPointerEnter={cancelClose}
          onPointerLeave={(event) => {
            if (event.pointerType !== "touch") scheduleClose();
          }}
        >
          <div className="category-mega-content">
            <div className="category-mega-departments">
              <p className="category-mega-label">Shfleto departamentet</p>
              <ul>
                {categoryTree.map((department) => (
                  <li key={department.name}>
                    <Link
                      className={department.name === activeDepartment.name ? "is-current" : ""}
                      href={categoryHref(department.name)}
                      onPointerEnter={(event) => {
                        if (event.pointerType !== "touch") setActiveDepartment(department);
                      }}
                      onFocus={() => setActiveDepartment(department)}
                    >
                      {department.name}
                      <span aria-hidden="true">→</span>
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
            <div className="category-mega-detail">
              <div className="category-mega-heading">
                <div>
                  <p className="category-mega-label">Eksploro</p>
                  <h2>{activeDepartment.name}</h2>
                </div>
                <Link className="category-mega-all" href={categoryHref(activeDepartment.name)}>
                  Shfleto të gjitha <span aria-hidden="true">→</span>
                </Link>
              </div>
              <div className="category-mega-groups">
                {activeDepartment.children?.map((category) => {
                  const categoryPath = `${activeDepartment.name} > ${category.name}`;
                  return (
                    <section className="category-mega-group" key={categoryPath}>
                      <h3>
                        <Link href={categoryHref(categoryPath)}>{category.name}</Link>
                      </h3>
                      {category.children && (
                        <ul>
                          {category.children.map((subcategory) => {
                            const subcategoryPath = `${categoryPath} > ${subcategory.name}`;
                            return (
                              <li key={subcategoryPath}>
                                <Link href={categoryHref(subcategoryPath)}>{subcategory.name}</Link>
                              </li>
                            );
                          })}
                        </ul>
                      )}
                    </section>
                  );
                })}
              </div>
              <div className="category-mega-footer">
                <Link href="/search">Shfleto katalogun <span aria-hidden="true">→</span></Link>
                <Link href="/merchants">Lista e shitësve <span aria-hidden="true">→</span></Link>
                <Link href="/seller">Apliko si shitës <span aria-hidden="true">→</span></Link>
              </div>
            </div>
          </div>
        </div>
      </div>
      <Link href="/search">Produktet</Link>
      <Link href="/merchants">Shitësit</Link>
      <Link href="/seller">Për shitësit</Link>
    </nav>
  );
}
