"use client";

import { Children, useCallback, useEffect, useRef, useState, type ReactNode } from "react";

export default function HomeCarousel({
  id,
  label,
  children,
  trackClassName = "",
  showDots = false,
}: {
  id: string;
  label: string;
  children: ReactNode;
  trackClassName?: string;
  showDots?: boolean;
}) {
  const slides = Children.toArray(children);
  const trackRef = useRef<HTMLDivElement>(null);
  const [activeIndex, setActiveIndex] = useState(0);
  const [canScrollBack, setCanScrollBack] = useState(false);
  const [canScrollForward, setCanScrollForward] = useState(slides.length > 1);

  const updatePosition = useCallback(() => {
    const track = trackRef.current;
    if (!track) return;

    const trackBounds = track.getBoundingClientRect();
    const visibleIndex = Array.from(track.children).findIndex((slide) =>
      slide.getBoundingClientRect().right > trackBounds.left + 2);

    setActiveIndex(Math.max(0, visibleIndex));
    setCanScrollBack(track.scrollLeft > 2);
    setCanScrollForward(track.scrollLeft + track.clientWidth < track.scrollWidth - 2);
  }, []);

  useEffect(() => {
    const track = trackRef.current;
    if (!track) return;
    let frame = 0;
    const schedulePositionUpdate = () => {
      window.cancelAnimationFrame(frame);
      frame = window.requestAnimationFrame(updatePosition);
    };

    track.addEventListener("scroll", schedulePositionUpdate, { passive: true });
    window.addEventListener("resize", schedulePositionUpdate);
    updatePosition();
    return () => {
      window.cancelAnimationFrame(frame);
      track.removeEventListener("scroll", schedulePositionUpdate);
      window.removeEventListener("resize", schedulePositionUpdate);
    };
  }, [updatePosition]);

  function scrollToSlide(index: number) {
    const track = trackRef.current;
    const slide = track?.children[index] as HTMLElement | undefined;
    if (!track || !slide) return;

    const distance = slide.getBoundingClientRect().left - track.getBoundingClientRect().left;
    const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    track.scrollBy({ left: distance, behavior: reduceMotion ? "auto" : "smooth" });
  }

  return (
    <div className="home-carousel" role="region" aria-label={label} aria-roledescription="karusel">
      {slides.length > 1 && (
        <div className="home-carousel-controls">
          {showDots && (
            <div className="home-carousel-dots" role="group" aria-label="Zgjidh fushatën">
              {slides.map((slide, index) => (
                <button
                  type="button"
                  className="home-carousel-dot"
                  key={index}
                  aria-label={`Shko te rrëshqitja ${index + 1}`}
                  aria-pressed={activeIndex === index}
                  aria-controls={`${id}-track`}
                  onClick={() => scrollToSlide(index)}
                />
              ))}
            </div>
          )}
          <div className="home-carousel-arrows">
            <button
              className="home-carousel-arrow"
              type="button"
              aria-label={`Rrëshqitja e mëparshme: ${label}`}
              aria-controls={`${id}-track`}
              disabled={!canScrollBack}
              onClick={() => scrollToSlide(Math.max(0, activeIndex - 1))}
            >
              <span aria-hidden="true">←</span>
            </button>
            <button
              className="home-carousel-arrow"
              type="button"
              aria-label={`Rrëshqitja tjetër: ${label}`}
              aria-controls={`${id}-track`}
              disabled={!canScrollForward}
              onClick={() => scrollToSlide(Math.min(slides.length - 1, activeIndex + 1))}
            >
              <span aria-hidden="true">→</span>
            </button>
          </div>
        </div>
      )}
      <div
        className={`home-carousel-track ${trackClassName}`.trim()}
        id={`${id}-track`}
        ref={trackRef}
        tabIndex={0}
        aria-label={label}
      >
        {slides.map((slide, index) => (
          <div
            className="home-carousel-item"
            key={index}
            role="group"
            aria-roledescription="rrëshqitje"
            aria-label={`${index + 1} nga ${slides.length}`}
          >
            {slide}
          </div>
        ))}
      </div>
    </div>
  );
}
