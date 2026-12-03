"use client";

import { useEffect, useRef, useState } from "react";
import { cn } from "@/lib/cn";
import styles from "./offline-status.module.css";

export default function OfflineStatus() {
  const [offline, setOffline] = useState(false);
  const [recentlyOnline, setRecentlyOnline] = useState(false);
  const onlineTimer = useRef<number | null>(null);

  useEffect(() => {
    // "Connection restored" only after an actual reconnect, not on every load.
    const updateStatus = (event?: Event) => {
      const isOffline = !navigator.onLine;
      setOffline(isOffline);
      if (!isOffline && event?.type === "online") {
        setRecentlyOnline(true);
        if (onlineTimer.current !== null) window.clearTimeout(onlineTimer.current);
        onlineTimer.current = window.setTimeout(() => setRecentlyOnline(false), 3_000);
      }
    };
    updateStatus();
    window.addEventListener("online", updateStatus);
    window.addEventListener("offline", updateStatus);
    return () => {
      window.removeEventListener("online", updateStatus);
      window.removeEventListener("offline", updateStatus);
      if (onlineTimer.current !== null) window.clearTimeout(onlineTimer.current);
    };
  }, []);

  if (!offline && !recentlyOnline) return null;

  return (
    <div className={cn(styles.banner, offline ? styles.offline : styles.online)} role="status" aria-live="polite">
      {offline ? "Je jashtë linje. Shfaqen vetëm faqet që janë ruajtur." : "Lidhja u rikthye."}
    </div>
  );
}
