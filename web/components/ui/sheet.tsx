"use client";

import { X } from "@/components/icons";
import {
  cloneElement, isValidElement, useCallback, useEffect, useId, useRef, useState,
  type MouseEvent, type ReactElement, type ReactNode,
} from "react";
import { cn } from "@/lib/cn";
import styles from "./sheet.module.css";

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
          styles.sheet,
          side === "right" && styles.right,
          side === "left" && styles.left,
          side === "bottom" && styles.bottom,
          className,
        )}
      >
        <div className={styles.header}>
          <div className={styles.heading}>
            <h2 id={titleId} className={styles.title}>{title}</h2>
            {description
              ? <p id={descriptionId} className={styles.description}>{description}</p>
              : <p id={descriptionId} className="sr-only">{title}</p>}
          </div>
          <button
            type="button"
            className={styles.close}
            aria-label="Mbyll"
            onClick={() => setOpen(false)}
          >
            <X className={styles.closeIcon} aria-hidden="true" />
          </button>
        </div>
        {/* The contents mount only while open, as with the former Radix dialog. */}
        {open && (
          <>
            <div className={styles.body}>{children}</div>
            {footer && <div className={styles.footer}>{footer}</div>}
          </>
        )}
      </dialog>
    </>
  );
}
