"use client";

import useEmblaCarousel from "embla-carousel-react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Children, useCallback, useEffect, useState, type ReactNode } from "react";
import { cn } from "@/lib/cn";

/**
 * Horizontal shelf built on Embla: swipe on touch, arrow buttons on desktop,
 * optional dots for banner-style slides. `slideClassName` controls how many
 * slides are visible per breakpoint.
 */
export default function HomeCarousel({
  id,
  label,
  children,
  slideClassName = "basis-[46%] sm:basis-[31%] lg:basis-[23.5%] xl:basis-[19%]",
  showDots = false,
  autoHeight = false,
}: {
  id: string;
  label: string;
  children: ReactNode;
  slideClassName?: string;
  showDots?: boolean;
  autoHeight?: boolean;
}) {
  const slides = Children.toArray(children);
  const [viewportRef, embla] = useEmblaCarousel({ align: "start", containScroll: "trimSnaps", skipSnaps: true });
  const [selected, setSelected] = useState(0);
  const [snaps, setSnaps] = useState<number[]>([]);
  const [canPrev, setCanPrev] = useState(false);
  const [canNext, setCanNext] = useState(false);

  const sync = useCallback(() => {
    if (!embla) return;
    setSelected(embla.selectedScrollSnap());
    setSnaps(embla.scrollSnapList());
    setCanPrev(embla.canScrollPrev());
    setCanNext(embla.canScrollNext());
  }, [embla]);

  useEffect(() => {
    if (!embla) return;
    embla.on("select", sync).on("reInit", sync);
    const frame = window.requestAnimationFrame(sync);
    return () => {
      window.cancelAnimationFrame(frame);
      embla.off("select", sync).off("reInit", sync);
    };
  }, [embla, sync]);

  return (
    <div className="relative" role="region" aria-label={label} aria-roledescription="karusel">
      <div className="overflow-hidden" ref={viewportRef} id={`${id}-track`}>
        <div className={cn("-ml-3 flex touch-pan-y sm:-ml-4", autoHeight ? "items-start" : "items-stretch")}>
          {slides.map((slide, index) => (
            <div
              className={cn("min-w-0 shrink-0 grow-0 pl-3 sm:pl-4 [&>*]:h-full", slideClassName)}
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
      {slides.length > 1 && (
        <>
          <button
            className="absolute -left-3 top-[38%] z-10 hidden size-10 -translate-y-1/2 place-items-center rounded-full border border-line bg-surface text-ink shadow-raised transition-opacity hover:bg-canvas disabled:pointer-events-none disabled:opacity-0 md:grid"
            type="button"
            aria-label={`Më parë: ${label}`}
            aria-controls={`${id}-track`}
            disabled={!canPrev}
            onClick={() => embla?.scrollPrev()}
          >
            <ChevronLeft className="size-5" aria-hidden="true" />
          </button>
          <button
            className="absolute -right-3 top-[38%] z-10 hidden size-10 -translate-y-1/2 place-items-center rounded-full border border-line bg-surface text-ink shadow-raised transition-opacity hover:bg-canvas disabled:pointer-events-none disabled:opacity-0 md:grid"
            type="button"
            aria-label={`Më pas: ${label}`}
            aria-controls={`${id}-track`}
            disabled={!canNext}
            onClick={() => embla?.scrollNext()}
          >
            <ChevronRight className="size-5" aria-hidden="true" />
          </button>
        </>
      )}
      {showDots && snaps.length > 1 && (
        <div className="mt-3 flex justify-center gap-1.5" role="group" aria-label="Zgjidh rrëshqitjen">
          {snaps.map((_, index) => (
            <button
              type="button"
              key={index}
              className={cn("h-2 rounded-full transition-all", selected === index ? "w-6 bg-brand-700" : "w-2 bg-line-strong hover:bg-muted")}
              aria-label={`Shko te rrëshqitja ${index + 1}`}
              aria-pressed={selected === index}
              aria-controls={`${id}-track`}
              onClick={() => embla?.scrollTo(index)}
            />
          ))}
        </div>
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
    <div className="mb-4 flex items-end justify-between gap-4">
      <div className="min-w-0">
        <h2 id={id} className="text-xl font-bold tracking-tight text-ink sm:text-[22px]">{title}</h2>
        {description && <p className="mt-0.5 text-[13.5px] text-muted">{description}</p>}
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
}
