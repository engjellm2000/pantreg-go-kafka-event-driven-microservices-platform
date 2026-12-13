"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { Menu } from "@/components/icons";
import { Sheet } from "@/components/ui/sheet";
import { currentSection, groups, roleLabels, type Counts, type Section } from "./staff";
import styles from "./admin-shell.module.css";

const CountsContext = createContext<Counts | null>(null);

/** How many items wait in each queue the signed-in role may see; null until loaded. */
export function useAdminCounts() {
  return useContext(CountsContext);
}

const RefreshCountsContext = createContext<() => void>(() => {});

/** Reloads the queue badges, for a screen whose decision just changed a queue. */
export function useRefreshCounts() {
  return useContext(RefreshCountsContext);
}

function badgeLabel(count: number | "50+") {
  return count === "50+" ? "më shumë se 50 në pritje" : `${count} në pritje`;
}

function AdminNav({ sections, counts, pathname, onNavigate }: {
  sections: Section[];
  counts: Counts;
  pathname: string;
  onNavigate?: () => void;
}) {
  const active = currentSection(pathname, sections);
  return (
    <nav aria-label="Seksionet e panelit" className={styles.nav}>
      {groups.map((group) => {
        const inGroup = sections.filter((section) => section.group === group.id);
        if (inGroup.length === 0) return null;
        return (
          <div key={group.id} className={styles.group}>
            <p className={styles.groupLabel} id={`admin-group-${group.id}`}>{group.label}</p>
            <ul className={styles.navList} aria-labelledby={`admin-group-${group.id}`}>
              {inGroup.map((section) => {
                const count = section.countKey ? counts[section.countKey] : undefined;
                return (
                  <li key={section.slug}>
                    <Link
                      href={section.href}
                      className={styles.navLink}
                      aria-current={active?.slug === section.slug ? "page" : undefined}
                      onClick={onNavigate}
                    >
                      <span>{section.label}</span>
                      {count !== undefined && count !== 0 && (
                        <span className={styles.badge}>
                          <span aria-hidden="true">{count}</span>
                          <span className="sr-only">{badgeLabel(count)}</span>
                        </span>
                      )}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        );
      })}
    </nav>
  );
}

/** The console frame: grouped sections with queue badges, the signed-in staff member, and the page. */
export function AdminShell({ role, email, displayName, sections, children }: {
  role: string;
  email: string;
  displayName: string;
  sections: Section[];
  children: ReactNode;
}) {
  const pathname = usePathname();
  const [counts, setCounts] = useState<Counts | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [countsVersion, setCountsVersion] = useState(0);
  const refreshCounts = useCallback(() => setCountsVersion((version) => version + 1), []);

  useEffect(() => {
    // Refreshed on each move between sections and after each decision
    // (useRefreshCounts), so a decided item leaves its badge.
    const controller = new AbortController();
    fetch("/api/admin/counts", { cache: "no-store", signal: controller.signal })
      .then((response) => (response.ok ? response.json() : {}))
      .then((next: Counts) => setCounts(next))
      .catch(() => {});
    return () => controller.abort();
  }, [pathname, countsVersion]);

  const who = (
    <div className={styles.identity}>
      <p className={styles.identityName}>{displayName}</p>
      {displayName !== email && <p className={styles.identityEmail}>{email}</p>}
      <p className={styles.identityRole}>{roleLabels[role] ?? role}</p>
    </div>
  );
  const active = currentSection(pathname, sections);

  return (
    <CountsContext value={counts}>
      <RefreshCountsContext value={refreshCounts}>
      <div className={`${styles.shell} admin-shell`}>
        <aside className={styles.sidebar} aria-label="Paneli i administrimit">
          {who}
          <AdminNav sections={sections} counts={counts ?? {}} pathname={pathname} />
        </aside>
        <div className={styles.mobileBar}>
          <Sheet
            open={menuOpen}
            onOpenChange={setMenuOpen}
            side="left"
            title="Paneli i administrimit"
            trigger={
              <button type="button" className={styles.menuButton}>
                <Menu aria-hidden="true" />
                <span>Menuja</span>
              </button>
            }
          >
            {who}
            <AdminNav sections={sections} counts={counts ?? {}} pathname={pathname} onNavigate={() => setMenuOpen(false)} />
          </Sheet>
          {active && <span className={styles.mobileTitle}>{active.label}</span>}
        </div>
        <main id="admin-content" className={styles.content}>{children}</main>
      </div>
      </RefreshCountsContext>
    </CountsContext>
  );
}
