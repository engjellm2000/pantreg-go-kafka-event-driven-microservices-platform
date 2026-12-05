"use client";

import { Children, useEffect, useRef, useState, type ReactNode } from "react";
import { ChevronLeft, ChevronRight } from "@/components/icons";
import styles from "./home-sections.module.css";

const slideMs = 7000;

/**
 * The home hero's rotating banners. Slides are rendered on the server and
 * stacked in one grid cell, so the banner keeps the tallest slide's height
 * and nothing jumps. It turns by itself only while nobody hovers or focuses
 * it, never with reduced motion, and the pause button stops it for good.
 */
export default function HeroSlides({ labels, children }: { labels: string[]; children: ReactNode }) {
  const slides = Children.toArray(children);
  const [index, setIndex] = useState(0);
  const [paused, setPaused] = useState(false);
  const [held, setHeld] = useState(false);
  const [reducedMotion, setReducedMotion] = useState(true);
  const root = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const query = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReducedMotion(query.matches);
    update();
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, []);

  const rotating = slides.length > 1 && !paused && !held && !reducedMotion;
  useEffect(() => {
    if (!rotating) return;
    const timer = window.setTimeout(() => setIndex((current) => (current + 1) % slides.length), slideMs);
    return () => window.clearTimeout(timer);
  }, [rotating, index, slides.length]);

  if (slides.length < 2) return <>{slides}</>;

  const go = (next: number) => setIndex((next + slides.length) % slides.length);
  return (
    <div
      ref={root}
      className={styles.slides}
      role="region"
      aria-roledescription="karusel"
      aria-label="Ofertat kryesore"
      onPointerEnter={() => setHeld(true)}
      onPointerLeave={() => setHeld(false)}
      onFocus={() => setHeld(true)}
      onBlur={(event) => { if (!root.current?.contains(event.relatedTarget as Node)) setHeld(false); }}
    >
      <div className={styles.slideStack}>
        {slides.map((slide, slideIndex) => (
          <div
            key={slideIndex}
            className={styles.slide}
            data-active={slideIndex === index}
            role="group"
            aria-roledescription="banner"
            aria-label={`${slideIndex + 1} nga ${slides.length}: ${labels[slideIndex] ?? ""}`}
            aria-hidden={slideIndex !== index}
            inert={slideIndex !== index}
          >
            {slide}
          </div>
        ))}
      </div>
      <div className={styles.slideControls}>
        <button type="button" className={styles.slideArrow} onClick={() => go(index - 1)} aria-label="Banneri i mëparshëm">
          <ChevronLeft aria-hidden="true" />
        </button>
        <div className={styles.slideDots}>
          {slides.map((_, slideIndex) => (
            <button
              key={slideIndex}
              type="button"
              className={styles.slideDot}
              aria-current={slideIndex === index}
              aria-label={`Banneri ${slideIndex + 1}: ${labels[slideIndex] ?? ""}`}
              onClick={() => go(slideIndex)}
            />
          ))}
        </div>
        <button type="button" className={styles.slideArrow} onClick={() => go(index + 1)} aria-label="Banneri tjetër">
          <ChevronRight aria-hidden="true" />
        </button>
        {!reducedMotion && (
          <button type="button" className={styles.slidePause} onClick={() => setPaused(!paused)} aria-pressed={paused}>
            {paused ? "Luaj" : "Ndal"}
            <span className="sr-only"> rrotullimin e bannerëve</span>
          </button>
        )}
      </div>
    </div>
  );
}
