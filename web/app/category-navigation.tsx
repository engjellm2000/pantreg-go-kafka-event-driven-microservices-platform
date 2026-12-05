"use client";

import dynamic from "next/dynamic";
import { useEffect, useRef, useState } from "react";
import { ChevronDown, Menu } from "@/components/icons";
import { cn } from "@/lib/cn";
import type { CategoryNode } from "./category-tree";
import styles from "./category-navigation.module.css";

const loadPanel = () => import("./category-panel");
const CategoryPanel = dynamic(loadPanel, { ssr: false });

export default function CategoryNavigation({ tree }: { tree: CategoryNode[] }) {
  const [isOpen, setIsOpen] = useState(false);
  const [activeDepartment, setActiveDepartment] = useState(tree[0]);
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
          onPointerEnter={() => void loadPanel()}
          onFocus={() => void loadPanel()}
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
          {/* Its code downloads on first open (or on hover, just before): the
              panel is large and most visits never open it. */}
          {isOpen && <CategoryPanel tree={tree} activeDepartment={activeDepartment} onActivate={setActiveDepartment} />}
        </div>
      </div>
    </nav>
  );
}
