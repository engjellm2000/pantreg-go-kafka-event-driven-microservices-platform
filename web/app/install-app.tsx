"use client";

import { Download } from "@/components/icons";
import { useInstallPrompt } from "./install-prompt";

/**
 * "Instalo aplikacionin" as an ordinary link-style button in the footer and the
 * mobile menu, shown only while the browser offers installation. It used to
 * float over the page and cover product buttons.
 */
export default function InstallAppButton({ className, iconClassName, listItem = false }: {
  className?: string;
  iconClassName?: string;
  /** Wrap it in an <li>, so a list gets no empty item when there is no offer. */
  listItem?: boolean;
}) {
  const { canInstall, install } = useInstallPrompt();
  if (!canInstall) return null;
  const button = (
    <button type="button" className={className} onClick={() => void install()}>
      {iconClassName && <Download className={iconClassName} aria-hidden="true" />}
      Instalo aplikacionin
    </button>
  );
  return listItem ? <li>{button}</li> : button;
}
