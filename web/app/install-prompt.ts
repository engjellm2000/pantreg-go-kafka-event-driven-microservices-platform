"use client";

import { useSyncExternalStore } from "react";

type InstallPromptEvent = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed"; platform: string }>;
};

// The browser offers installation once, early and at a moment of its choosing,
// so the offer is caught here as soon as this module loads (the header imports
// it) and kept for the menu and footer entries that use it.
let saved: InstallPromptEvent | null = null;
const listeners = new Set<() => void>();
const notify = () => listeners.forEach((listener) => listener());

if (typeof window !== "undefined") {
  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault();
    saved = event as InstallPromptEvent;
    notify();
  });
  window.addEventListener("appinstalled", () => {
    saved = null;
    notify();
  });
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** Whether the browser can install the app now, and the action that asks it to. */
export function useInstallPrompt() {
  const canInstall = useSyncExternalStore(subscribe, () => saved !== null, () => false);
  async function install() {
    const prompt = saved;
    if (!prompt) return;
    await prompt.prompt();
    await prompt.userChoice;
    // The offer can be used only once, accepted or not.
    saved = null;
    notify();
  }
  return { canInstall, install };
}
