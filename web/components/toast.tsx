"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { AlertCircle, CheckCircle2, X } from "@/components/icons";
import { cn } from "@/lib/cn";
import styles from "./toast.module.css";

/**
 * Toast notifications ("U shtua në shportë"). Call toast.success / toast.error
 * from anywhere in client code; <Toaster /> in the root layout shows them.
 *
 * Screen readers hear each toast through two hidden live regions that only
 * ever hold text (polite for success, assertive for errors). The visible
 * toasts carry buttons, so they are deliberately not a live region.
 */

type ToastAction = { label: string; onClick: () => void };
type ToastOptions = { description?: string; action?: ToastAction };
type Toast = ToastOptions & { id: number; tone: "success" | "error"; title: string };

const DURATION_MS = 3500;
const MAX_VISIBLE = 3;

let toasts: Toast[] = [];
let nextId = 1;
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((listener) => listener());
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};
const noToasts: Toast[] = [];

function show(tone: Toast["tone"], title: string, options: ToastOptions = {}) {
  toasts = [...toasts, { ...options, id: nextId++, tone, title }].slice(-MAX_VISIBLE);
  emit();
}

function dismiss(id: number) {
  toasts = toasts.filter((item) => item.id !== id);
  emit();
}

export const toast = {
  success: (title: string, options?: ToastOptions) => show("success", title, options),
  error: (title: string, options?: ToastOptions) => show("error", title, options),
};

export function Toaster() {
  const items = useSyncExternalStore(subscribe, () => toasts, () => noToasts);
  const latest = items.at(-1);
  const message = latest ? [latest.title, latest.description].filter(Boolean).join(". ") : "";

  return (
    <>
      <p className="sr-only" role="status">{latest?.tone === "success" ? message : ""}</p>
      <p className="sr-only" role="alert">{latest?.tone === "error" ? message : ""}</p>
      <section
        aria-label="Njoftimet"
        className={styles.viewport}
      >
        <ol className={styles.list}>
          {items.map((item) => <ToastCard key={item.id} toast={item} />)}
        </ol>
      </section>
    </>
  );
}

function ToastCard({ toast: item }: { toast: Toast }) {
  const [paused, setPaused] = useState(false);
  const remaining = useRef(DURATION_MS);
  const startedAt = useRef(0);

  // Count down only while the pointer and keyboard focus are elsewhere.
  useEffect(() => {
    if (paused) return;
    startedAt.current = Date.now();
    const timer = window.setTimeout(() => dismiss(item.id), remaining.current);
    return () => {
      window.clearTimeout(timer);
      remaining.current -= Date.now() - startedAt.current;
    };
  }, [paused, item.id]);

  const success = item.tone === "success";
  const Icon = success ? CheckCircle2 : AlertCircle;
  return (
    <li
      className={cn(
        styles.toast,
        success ? styles.success : styles.error,
      )}
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={() => setPaused(false)}
    >
      <Icon className={styles.icon} aria-hidden="true" />
      <div className={styles.content}>
        <p className={styles.title}>{item.title}</p>
        {item.description && <p className={styles.description}>{item.description}</p>}
        {item.action && (
          <button
            type="button"
            className={styles.action}
            onClick={() => { item.action?.onClick(); dismiss(item.id); }}
          >
            {item.action.label}
          </button>
        )}
      </div>
      <button
        type="button"
        className={styles.dismiss}
        aria-label="Mbyll njoftimin"
        onClick={() => dismiss(item.id)}
      >
        <X className={styles.dismissIcon} aria-hidden="true" />
      </button>
    </li>
  );
}
