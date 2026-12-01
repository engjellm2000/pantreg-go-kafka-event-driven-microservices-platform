"use client";

import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";

type InstallPromptEvent = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed"; platform: string }>;
};

export default function InstallApp() {
  const pathname = usePathname();
  const [promptEvent, setPromptEvent] = useState<InstallPromptEvent | null>(null);

  useEffect(() => {
    const capturePrompt = (event: Event) => {
      event.preventDefault();
      setPromptEvent(event as InstallPromptEvent);
    };
    const handleInstalled = () => setPromptEvent(null);
    window.addEventListener("beforeinstallprompt", capturePrompt);
    window.addEventListener("appinstalled", handleInstalled);
    return () => {
      window.removeEventListener("beforeinstallprompt", capturePrompt);
      window.removeEventListener("appinstalled", handleInstalled);
    };
  }, []);

  const shoppingRoute = pathname === "/" ||
    pathname === "/cart" ||
    pathname === "/checkout" ||
    pathname === "/search" ||
    pathname.startsWith("/products/");

  if (!promptEvent || shoppingRoute) return null;

  async function installApp() {
    const currentPrompt = promptEvent;
    if (!currentPrompt) return;
    await currentPrompt.prompt();
    await currentPrompt.userChoice;
    setPromptEvent(null);
  }

  return (
    <button className="fixed bottom-4 right-4 z-40 rounded-full bg-brand-800 px-4 py-2.5 text-[13.5px] font-semibold text-white shadow-raised hover:bg-brand-900" type="button" onClick={() => void installApp()}>
      Instalo aplikacionin
    </button>
  );
}
