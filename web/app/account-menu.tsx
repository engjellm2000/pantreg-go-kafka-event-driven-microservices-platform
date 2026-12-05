"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useId, useRef, useState } from "react";
import { ChevronDown, Heart, LifeBuoy, LogOut, Package, RotateCcw, ShieldCheck, UserRound } from "@/components/icons";
import { toast } from "@/components/toast";
import { useFavorites } from "./favorites-provider";
import styles from "./account-menu.module.css";

const links = [
  { href: "/account#porosite", label: "Porositë e mia", Icon: Package },
  { href: "/account#te-ruajtura", label: "Të ruajturat", Icon: Heart },
  { href: "/account#kthime", label: "Kthimet", Icon: RotateCcw },
  { href: "/account#te-dhenat", label: "Të dhënat e mia", Icon: UserRound },
  { href: "/account#siguria", label: "Siguria", Icon: ShieldCheck },
  { href: "/account#ndihme", label: "Ndihmë", Icon: LifeBuoy },
];

/**
 * The header's account control. Guests get one link to the sign-in page;
 * signed-in shoppers get their name and a small menu with sign-out.
 */
export default function AccountMenu() {
  const { authStatus, displayName } = useFavorites();
  // Open only on the page where it was opened: navigating closes it.
  const [openOn, setOpenOn] = useState<string | null>(null);
  const [signingOut, setSigningOut] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const menuId = useId();
  const pathname = usePathname();
  const firstName = displayName.trim().split(/\s+/)[0] ?? "";
  const open = openOn !== null && openOn === pathname;
  const setOpen = (value: boolean) => setOpenOn(value ? pathname : null);

  useEffect(() => {
    if (!open) return;
    const onPointer = (event: PointerEvent) => {
      if (!root.current?.contains(event.target as Node)) setOpenOn(null);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") { setOpenOn(null); button.current?.focus(); }
    };
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  // Confirms a sign-out after the full page load that follows it.
  useEffect(() => {
    const url = new URL(window.location.href);
    if (url.searchParams.get("dole") !== "1") return;
    url.searchParams.delete("dole");
    window.history.replaceState(null, "", `${url.pathname}${url.search}${url.hash}`);
    toast.success("Dole nga llogaria. Shihemi së shpejti!");
  }, []);

  async function signOut() {
    if (signingOut) return;
    setSigningOut(true);
    try {
      const response = await fetch("/api/auth/logout", { method: "POST" });
      if (!response.ok && response.status !== 401) throw new Error("logout failed");
      setOpen(false);
      // A full load, so no signed-in state (wishlist, account data) is left
      // in memory on a shared device.
      // eslint-disable-next-line @next/next/no-location-assign-relative-destination -- a full load is the point
      window.location.assign("/?dole=1");
    } catch {
      toast.error("Dalja nga llogaria nuk u krye. Provo përsëri.");
    } finally {
      setSigningOut(false);
    }
  }

  if (authStatus !== "authenticated") {
    const loginHref = pathname && pathname !== "/" && !pathname.startsWith("/login")
      ? `/login?next=${encodeURIComponent(pathname)}`
      : "/login";
    return (
      <Link href={loginHref} className={styles.trigger}>
        <UserRound className={styles.icon} aria-hidden="true" />
        <span className={styles.text}>
          <span className={styles.small}>Mirë se erdhe</span>
          <span className={styles.strong}>Hyr / Regjistrohu</span>
        </span>
        <span className="sr-only">{" "}Hyr ose krijo llogari</span>
      </Link>
    );
  }

  return (
    <div className={styles.root} ref={root}>
      <button
        ref={button}
        type="button"
        className={styles.trigger}
        aria-expanded={open}
        aria-controls={menuId}
        onClick={() => setOpen(!open)}
      >
        <span className={styles.avatar} aria-hidden="true">{(firstName[0] ?? "P").toLocaleUpperCase("sq")}</span>
        <span className={styles.text}>
          <span className={styles.small}>Përshëndetje{firstName ? `, ${firstName}` : ""}</span>
          <span className={styles.strong}>Llogaria <ChevronDown className={styles.chevron} aria-hidden="true" /></span>
        </span>
        <span className="sr-only">{" "}Menyja e llogarisë</span>
      </button>
      <div id={menuId} className={styles.panel} hidden={!open}>
        <p className={styles.panelName}>{displayName || "Llogaria ime"}</p>
        <ul className={styles.list}>
          {links.map(({ href, label, Icon }) => (
            <li key={href}>
              <Link href={href} className={styles.item} onClick={() => setOpen(false)}>
                <Icon aria-hidden="true" /> {label}
              </Link>
            </li>
          ))}
        </ul>
        <button type="button" className={`${styles.item} ${styles.signOut}`} onClick={signOut} disabled={signingOut}>
          <LogOut aria-hidden="true" /> {signingOut ? "Po dilet…" : "Dil nga llogaria"}
        </button>
      </div>
    </div>
  );
}
