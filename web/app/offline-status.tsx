"use client";

import { useEffect, useRef, useState } from "react";

export default function OfflineStatus() {
  const [offline, setOffline] = useState(false);
  const [recentlyOnline, setRecentlyOnline] = useState(false);
  const onlineTimer = useRef<number | null>(null);

  useEffect(() => {
    const updateStatus = () => {
      const isOffline = !navigator.onLine;
      setOffline(isOffline);
      if (!isOffline) {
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
    <div className={`px-4 py-2 text-center text-[13px] font-medium ${offline ? "bg-warning-50 text-warning-600" : "bg-success-50 text-success-700"}`} role="status" aria-live="polite">
      {offline ? "Je jashtë linje. Shfaqen vetëm faqet që janë ruajtur." : "Lidhja u rikthye."}
    </div>
  );
}
