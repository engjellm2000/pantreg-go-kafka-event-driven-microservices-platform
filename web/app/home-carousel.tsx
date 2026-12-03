"use client";

import { ChevronLeft, ChevronRight } from "@/components/icons";
import { Children, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { cn } from "@/lib/cn";
import styles from "./home-carousel.module.css";

/**
 * Horizontal shelf on native scrolling with CSS scroll-snap: swipe and
 * trackpad scrolling come from the browser, arrow buttons on desktop step
 * one slide at a time. `slideClassName` sets how many slides are visible per
 * breakpoint.
 */
export default function HomeCarousel({
  id,
  label,
  children,
  slideClassName = styles.slideSize,
}: {
  id: string;
  label: string;
  children: ReactNode;
  slideClassName?: string;
}) {
  const slides = Children.toArray(children);
  const trackRef = useRef<HTMLDivElement>(null);
  const [canPrev, setCanPrev] = useState(false);
  const [canNext, setCanNext] = useState(false);

  const sync = useCallback(() => {
    const track = trackRef.current;
    if (!track) return;
    const max = track.scrollWidth - track.clientWidth;
    setCanPrev(track.scrollLeft > 1);
    setCanNext(track.scrollLeft < max - 1);
  }, []);

  useEffect(() => {
    const track = trackRef.current;
    if (!track) return;
    // State updates are skipped when nothing changed, so syncing on every
    // scroll event is cheap (and, unlike animation frames, also runs in a
    // background tab).
    const resize = new ResizeObserver(sync);
    resize.observe(track);
    track.addEventListener("scroll", sync, { passive: true });
    sync();
    return () => {
      resize.disconnect();
      track.removeEventListener("scroll", sync);
    };
  }, [sync]);

  /** Scrolls so the next (or previous) slide starts at the left edge. */
  const step = (direction: 1 | -1) => {
    const track = trackRef.current;
    if (!track) return;
    // Each slide's start in the track's scroll coordinates.
    const origin = track.getBoundingClientRect().left - track.scrollLeft;
    const starts = [...track.children].map((slide) => Math.round(slide.getBoundingClientRect().left - origin));
    const target = direction === 1
      ? starts.find((start) => start > track.scrollLeft + 1)
      : [...starts].reverse().find((start) => start < track.scrollLeft - 1);
    if (target === undefined) return;
    track.scrollTo({ left: target, behavior: "smooth" });
    // Set the arrows from the destination now: scroll events only arrive as
    // frames are drawn, which a background tab does not do.
    const max = track.scrollWidth - track.clientWidth;
    setCanPrev(target > 1);
    setCanNext(Math.min(target, max) < max - 1);
  };

  return (
    <div className={styles.carousel} role="region" aria-label={label} aria-roledescription="karusel">
      <div
        ref={trackRef}
        id={`${id}-track`}
        className={styles.track}
      >
        {slides.map((slide, index) => (
          <div
            className={cn(styles.slide, slideClassName)}
            key={index}
            role="group"
            aria-roledescription="rrëshqitje"
            aria-label={`${index + 1} nga ${slides.length}`}
          >
            {slide}
          </div>
        ))}
      </div>
      {slides.length > 1 && (
        <>
          <button
            className={styles.arrowPrev}
            type="button"
            aria-label={`Më parë: ${label}`}
            aria-controls={`${id}-track`}
            disabled={!canPrev}
            onClick={() => step(-1)}
          >
            <ChevronLeft className={styles.arrowIcon} aria-hidden="true" />
          </button>
          <button
            className={styles.arrowNext}
            type="button"
            aria-label={`Më pas: ${label}`}
            aria-controls={`${id}-track`}
            disabled={!canNext}
            onClick={() => step(1)}
          >
            <ChevronRight className={styles.arrowIcon} aria-hidden="true" />
          </button>
        </>
      )}
    </div>
  );
}

export function SectionHeading({
  id,
  title,
  description,
  action,
}: {
  id?: string;
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className={styles.heading}>
      <div className={styles.headingText}>
        <h2 id={id} className={styles.title}>{title}</h2>
        {description && <p className={styles.description}>{description}</p>}
      </div>
      {action && <div className={styles.action}>{action}</div>}
    </div>
  );
}
