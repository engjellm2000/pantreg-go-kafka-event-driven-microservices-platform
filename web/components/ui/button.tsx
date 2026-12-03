import { cn, variants, type VariantProps } from "@/lib/cn";
import Link from "next/link";
import type { ComponentProps } from "react";
import styles from "./button.module.css";

export const buttonVariants = variants(
  styles.button,
  {
    variants: {
      variant: {
        primary: styles.primary,
        cta: styles.cta,
        secondary: styles.secondary,
        ghost: styles.ghost,
        link: styles.link,
        danger: styles.danger,
        "danger-outline": styles.dangerOutline,
      },
      size: {
        sm: styles.sm,
        md: styles.md,
        lg: styles.lg,
        icon: styles.icon,
        "icon-sm": styles.iconSm,
      },
      block: { true: styles.block },
    },
    compoundVariants: [{ variant: "link", className: styles.linkSize }],
    defaultVariants: { variant: "secondary", size: "md" },
  },
);

type ButtonVariantProps = VariantProps<typeof buttonVariants>;

export function Button({
  className,
  variant,
  size,
  block,
  type = "button",
  ...props
}: ComponentProps<"button"> & ButtonVariantProps) {
  return <button type={type} className={cn(buttonVariants({ variant, size, block }), className)} {...props} />;
}

export function ButtonLink({
  className,
  variant,
  size,
  block,
  ...props
}: ComponentProps<typeof Link> & ButtonVariantProps) {
  return <Link className={cn(buttonVariants({ variant, size, block }), className)} {...props} />;
}
