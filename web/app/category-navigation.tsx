"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronRight, Menu } from "@/components/icons";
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
      className="relative"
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
          className="flex h-9 shrink-0 items-center gap-2 whitespace-nowrap rounded-md bg-brand-800 px-3.5 text-[13.5px] font-semibold text-white hover:bg-brand-900 aria-expanded:bg-brand-900"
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
          <Menu className="size-4" aria-hidden="true" />
          Të gjitha kategoritë
          <ChevronDown className={`size-4 transition-transform ${isOpen ? "rotate-180" : ""}`} aria-hidden="true" />
        </button>
        <div
          className="absolute left-0 top-full z-50 pt-1.5"
          id="category-mega-panel"
          hidden={!isOpen}
          onPointerEnter={cancelClose}
          onPointerLeave={(event) => {
            if (event.pointerType !== "touch") scheduleClose();
          }}
        >
          {/* Rendered only while open: the panel is large and every page would otherwise ship it hidden. */}
          {isOpen && <div className="flex w-[min(1000px,calc(100vw-4rem))] overflow-hidden rounded-lg border border-line bg-surface shadow-popover">
            <div className="w-64 shrink-0 border-r border-line bg-canvas py-2">
              <p className="px-4 pb-1 pt-2 text-[11.5px] font-semibold uppercase tracking-wide text-muted">Departamentet</p>
              <ul>
                {categoryTree.map((department) => {
                  const current = department.name === activeDepartment.name;
                  return (
                    <li key={department.name}>
                      <Link
                        className={`flex items-center justify-between px-4 py-2.5 text-[14px] font-medium ${current ? "bg-surface text-brand-700" : "text-ink-soft hover:bg-surface hover:text-ink"}`}
                        aria-current={current ? "true" : undefined}
                        href={categoryHref(department.name)}
                        onPointerEnter={(event) => {
                          if (event.pointerType !== "touch") setActiveDepartment(department);
                        }}
                        onFocus={() => setActiveDepartment(department)}
                      >
                        {department.name}
                        <ChevronRight className="size-4 opacity-60" aria-hidden="true" />
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </div>
            <div className="min-w-0 flex-1 p-6">
              <div className="mb-5 flex items-center justify-between gap-4 border-b border-line pb-4">
                <h2 className="text-lg font-bold text-ink">{activeDepartment.name}</h2>
                <Link className="flex items-center gap-1 text-[13.5px] font-semibold text-brand-700 hover:underline" href={categoryHref(activeDepartment.name)}>
                  Shiko të gjitha <ChevronRight className="size-4" aria-hidden="true" />
                </Link>
              </div>
              <div className="grid grid-cols-3 gap-x-8 gap-y-6">
                {activeDepartment.children?.map((category) => {
                  const categoryPath = `${activeDepartment.name} > ${category.name}`;
                  return (
                    <section key={categoryPath}>
                      <h3 className="mb-1.5 text-[14px] font-semibold text-ink">
                        <Link className="hover:text-brand-700 hover:underline" href={categoryHref(categoryPath)}>{category.name}</Link>
                      </h3>
                      {category.children && (
                        <ul className="space-y-1">
                          {category.children.map((subcategory) => {
                            const subcategoryPath = `${categoryPath} > ${subcategory.name}`;
                            return (
                              <li key={subcategoryPath}>
                                <Link className="text-[13.5px] text-muted hover:text-brand-700 hover:underline" href={categoryHref(subcategoryPath)}>{subcategory.name}</Link>
                              </li>
                            );
                          })}
                        </ul>
                      )}
                    </section>
                  );
                })}
              </div>
              <div className="mt-6 flex flex-wrap gap-x-6 gap-y-2 border-t border-line pt-4 text-[13.5px] font-medium">
                <Link className="text-ink-soft hover:text-brand-700" href="/search">Shfleto katalogun</Link>
                <Link className="text-ink-soft hover:text-brand-700" href="/merchants">Lista e dyqaneve</Link>
                <Link className="text-ink-soft hover:text-brand-700" href="/seller">Apliko si shitës</Link>
              </div>
            </div>
          </div>}
        </div>
      </div>
    </nav>
  );
}
