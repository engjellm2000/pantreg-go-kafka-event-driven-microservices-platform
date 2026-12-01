"use client";

import type { PointerEvent, ReactNode } from "react";

export default function HomeShowcaseStage({
  children,
  label,
}: {
  children: ReactNode;
  label: string;
}) {
  function handlePointerMove(event: PointerEvent<HTMLDivElement>) {
    if (event.pointerType !== "mouse" || window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      return;
    }

    const stage = event.currentTarget;
    const bounds = stage.getBoundingClientRect();
    if (bounds.width === 0 || bounds.height === 0) return;

    const x = Math.min(1, Math.max(0, (event.clientX - bounds.left) / bounds.width));
    const y = Math.min(1, Math.max(0, (event.clientY - bounds.top) / bounds.height));

    stage.style.setProperty("--showcase-glow-x", `${(x * 100).toFixed(1)}%`);
    stage.style.setProperty("--showcase-glow-y", `${(y * 100).toFixed(1)}%`);
    stage.style.setProperty("--showcase-tilt-x", `${((0.5 - y) * 3.8).toFixed(2)}deg`);
    stage.style.setProperty("--showcase-tilt-y", `${((x - 0.5) * 4.2).toFixed(2)}deg`);
    stage.style.setProperty("--showcase-card-primary-x", `${((0.5 - x) * 30).toFixed(1)}px`);
    stage.style.setProperty("--showcase-card-primary-y", `${((0.5 - y) * 26).toFixed(1)}px`);
    stage.style.setProperty("--showcase-card-secondary-x", `${((x - 0.5) * 42).toFixed(1)}px`);
    stage.style.setProperty("--showcase-card-secondary-y", `${((y - 0.5) * 34).toFixed(1)}px`);
  }

  function handlePointerLeave(event: PointerEvent<HTMLDivElement>) {
    const stage = event.currentTarget;
    stage.style.removeProperty("--showcase-glow-x");
    stage.style.removeProperty("--showcase-glow-y");
    stage.style.removeProperty("--showcase-tilt-x");
    stage.style.removeProperty("--showcase-tilt-y");
    stage.style.removeProperty("--showcase-card-primary-x");
    stage.style.removeProperty("--showcase-card-primary-y");
    stage.style.removeProperty("--showcase-card-secondary-x");
    stage.style.removeProperty("--showcase-card-secondary-y");
  }

  return (
    <div
      className="hero-featured"
      role="group"
      aria-label={label}
      onPointerMove={handlePointerMove}
      onPointerLeave={handlePointerLeave}
    >
      <span className="hero-showcase-glow" aria-hidden="true" />
      {children}
    </div>
  );
}
