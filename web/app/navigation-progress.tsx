"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";

const START_EVENT = "shopclass:navigation-start";

/** Starts the bar for navigations that do not come from a link click (router.push). */
export function startNavigationProgress() {
  window.dispatchEvent(new Event(START_EVENT));
}

// Runs in the capture phase: next/link calls preventDefault() on the clicks it
// handles, so a bubbling listener would never see a Link navigation.
function isInternalNavigation(event: MouseEvent): boolean {
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
    return false;
  }
  const anchor = (event.target as Element | null)?.closest?.("a[href]");
  if (!(anchor instanceof HTMLAnchorElement)) return false;
  if (anchor.target && anchor.target !== "_self") return false;
  if (anchor.hasAttribute("download")) return false;
  const url = new URL(anchor.href, window.location.href);
  if (url.origin !== window.location.origin) return false;
  // Same page (or a hash jump on it): nothing to wait for.
  return url.pathname !== window.location.pathname || url.search !== window.location.search;
}

/**
 * Slim bar at the top of the window while a client-side navigation is in
 * flight. Pages render on the server without a loading skeleton, so without
 * it a click on an uncached page (search) gives no feedback until the new
 * page arrives. Purely visual: the route announcer tells screen readers about
 * the new page.
 */
export default function NavigationProgress() {
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const [progress, setProgress] = useState(0);
  const [visible, setVisible] = useState(false);
  const active = useRef(false);
  const timers = useRef<number[]>([]);

  function clearTimers() {
    timers.current.forEach((timer) => window.clearTimeout(timer));
    timers.current = [];
  }

  function finish() {
    if (!active.current) return;
    active.current = false;
    clearTimers();
    setProgress(100);
    timers.current.push(window.setTimeout(() => setVisible(false), 250));
    timers.current.push(window.setTimeout(() => setProgress(0), 500));
  }

  function start() {
    if (active.current) return;
    active.current = true;
    clearTimers();
    setVisible(true);
    setProgress(12);
    // Ease towards 90% so the bar keeps moving on slow responses.
    let value = 12;
    const trickle = () => {
      value += (90 - value) * 0.12;
      setProgress(value);
      timers.current.push(window.setTimeout(trickle, 250));
    };
    timers.current.push(window.setTimeout(trickle, 150));
    // Never leave a bar stuck if a navigation is abandoned.
    timers.current.push(window.setTimeout(finish, 12_000));
  }

  useEffect(() => {
    const onClick = (event: MouseEvent) => {
      if (isInternalNavigation(event)) start();
    };
    document.addEventListener("click", onClick, true);
    window.addEventListener(START_EVENT, start);
    return () => {
      document.removeEventListener("click", onClick, true);
      window.removeEventListener(START_EVENT, start);
      clearTimers();
    };
    // start/finish only touch refs and state setters.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    finish();
    // The new route has rendered once pathname or query changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pathname, searchParams]);

  return (
    <div
      aria-hidden="true"
      className="pointer-events-none fixed inset-x-0 top-0 z-[70] h-[3px]"
      style={{ opacity: visible ? 1 : 0, transition: "opacity 250ms ease" }}
    >
      <div
        data-navigation-progress={visible ? "active" : "idle"}
        className="h-full bg-cta-600 shadow-[0_0_8px_rgb(201_79_32/0.6)]"
        style={{ width: `${progress}%`, transition: progress === 0 ? "none" : "width 250ms ease" }}
      />
    </div>
  );
}
