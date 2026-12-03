"use client";

import { X } from "@/components/icons";
import {
  cloneElement, isValidElement, useCallback, useEffect, useId, useRef, useState,
  type MouseEvent, type ReactElement, type ReactNode,
} from "react";
import { cn } from "@/lib/cn";

type TriggerProps = { onClick?: (event: MouseEvent<HTMLElement>) => void };

/**
 * Slide-over panel (mobile menu, mobile filters) on the native <dialog>.
 * showModal() keeps focus inside, makes the page behind inert, closes on
 * Escape and returns focus to the trigger; we add backdrop clicks and a
 * page scroll lock. Controlled with open/onOpenChange, or self-managed.
 */
export function Sheet({
  open: controlledOpen,
  onOpenChange,
  trigger,
  title,
  description,
  side = "right",
  children,
  footer,
  className,
}: {
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  trigger?: ReactNode;
  title: ReactNode;
  description?: ReactNode;
  side?: "left" | "right" | "bottom";
  children: ReactNode;
  footer?: ReactNode;
  className?: string;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [ownOpen, setOwnOpen] = useState(false);
  const open = controlledOpen ?? ownOpen;
  const id = useId();
  const titleId = `${id}-title`;
  const descriptionId = `${id}-description`;

  const setOpen = useCallback((next: boolean) => {
    if (controlledOpen === undefined) setOwnOpen(next);
    onOpenChange?.(next);
  }, [controlledOpen, onOpenChange]);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      dialog.showModal();
      const root = document.documentElement;
      const previous = root.style.overflow;
      root.style.overflow = "hidden";
      return () => {
        root.style.overflow = previous;
        if (dialog.open) dialog.close();
      };
    }
    if (!open && dialog.open) dialog.close();
  }, [open]);

  const triggerElement = isValidElement<TriggerProps>(trigger)
    ? cloneElement(trigger as ReactElement<TriggerProps & Record<string, unknown>>, {
      "aria-haspopup": "dialog",
      "aria-expanded": open,
      onClick: (event: MouseEvent<HTMLElement>) => {
        trigger.props.onClick?.(event);
        if (!event.defaultPrevented) setOpen(true);
      },
    })
    : trigger;

  return (
    <>
      {triggerElement}
      <dialog
        ref={dialogRef}
        aria-labelledby={titleId}
        aria-describedby={descriptionId}
        // Escape: let React state drive the close so the parent stays in sync.
        onCancel={(event) => { event.preventDefault(); setOpen(false); }}
        // A click on the dialog box itself (outside the panel) is the backdrop.
        onClick={(event) => { if (event.target === event.currentTarget) setOpen(false); }}
        className={cn(
          "fixed m-0 flex max-h-none max-w-none flex-col border-0 bg-surface p-0 text-ink shadow-popover backdrop:bg-ink/45 backdrop:animate-fade-in focus:outline-none [&:not([open])]:hidden",
          side === "right" && "inset-y-0 left-auto right-0 h-dvh w-[min(92vw,400px)] animate-slide-in-right",
          side === "left" && "inset-y-0 left-0 right-auto h-dvh w-[min(92vw,360px)] animate-slide-in-left",
          side === "bottom" && "inset-x-0 bottom-0 top-auto max-h-[88dvh] w-full rounded-t-xl animate-slide-up",
          className,
        )}
      >
        <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
          <div className="min-w-0">
            <h2 id={titleId} className="text-base font-semibold text-ink">{title}</h2>
            {description
              ? <p id={descriptionId} className="text-[13px] text-muted">{description}</p>
              : <p id={descriptionId} className="sr-only">{title}</p>}
          </div>
          <button
            type="button"
            className="grid size-9 place-items-center rounded-md text-ink-soft hover:bg-canvas hover:text-ink"
            aria-label="Mbyll"
            onClick={() => setOpen(false)}
          >
            <X className="size-5" aria-hidden="true" />
          </button>
        </div>
        {/* The contents mount only while open, as with the former Radix dialog. */}
        {open && (
          <>
            <div className="min-h-0 flex-1 overflow-y-auto">{children}</div>
            {footer && <div className="border-t border-line p-4">{footer}</div>}
          </>
        )}
      </dialog>
    </>
  );
}
