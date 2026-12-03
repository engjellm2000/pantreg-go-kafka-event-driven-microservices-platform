import { cn, variants, type VariantProps } from "@/lib/cn";
import { cloneElement, isValidElement, type ComponentProps, type ReactNode } from "react";
import styles from "./primitives.module.css";

export function Card({ className, ...props }: ComponentProps<"div">) {
  return <div className={cn(styles.card, className)} {...props} />;
}

export function CardHeader({
  title,
  description,
  action,
  className,
  as: Heading = "h2",
}: {
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
  className?: string;
  as?: "h1" | "h2" | "h3";
}) {
  return (
    <div className={cn(styles.cardHeader, className)}>
      <div className={styles.shrinkable}>
        <Heading className={styles.cardTitle}>{title}</Heading>
        {description && <p className={styles.cardDescription}>{description}</p>}
      </div>
      {action}
    </div>
  );
}

export const badgeVariants = variants(
  styles.badge,
  {
    variants: {
      tone: {
        neutral: styles.toneNeutral,
        brand: styles.toneBrand,
        success: styles.toneSuccess,
        warning: styles.toneWarning,
        danger: styles.toneDanger,
        deal: styles.toneDeal,
        dark: styles.toneDark,
      },
    },
    defaultVariants: { tone: "neutral" },
  },
);

export function Badge({
  className,
  tone,
  ...props
}: ComponentProps<"span"> & VariantProps<typeof badgeVariants>) {
  return <span className={cn(badgeVariants({ tone }), className)} {...props} />;
}

export const fieldClass =
  styles.field;

export function Input({ className, ...props }: ComponentProps<"input">) {
  return <input className={cn(fieldClass, styles.input, className)} {...props} />;
}

export function Textarea({ className, ...props }: ComponentProps<"textarea">) {
  return <textarea className={cn(fieldClass, styles.textarea, className)} {...props} />;
}

export function NativeSelect({ className, ...props }: ComponentProps<"select">) {
  return (
    <select
      className={cn(
        fieldClass,
        styles.select,
        className,
      )}
      {...props}
    />
  );
}

export function Label({ className, ...props }: ComponentProps<"label">) {
  return <label className={cn(styles.label, className)} {...props} />;
}

/** The id of a Field's hint, for aria-describedby on a control it wraps indirectly. */
export function fieldHintId(htmlFor: string) {
  return `${htmlFor}-hint`;
}

/** The id of a Field's error message. */
export function fieldErrorId(htmlFor: string) {
  return `${htmlFor}-error`;
}

export function Field({
  label,
  htmlFor,
  hint,
  error,
  optional,
  children,
  className,
}: {
  label: ReactNode;
  htmlFor: string;
  hint?: ReactNode;
  error?: ReactNode;
  optional?: boolean;
  children: ReactNode;
  className?: string;
}) {
  // Screen readers read the hint or error with the field: link them when the
  // field is the direct child (a wrapped field sets aria-describedby itself,
  // with fieldHintId / fieldErrorId).
  const describedBy = error ? fieldErrorId(htmlFor) : hint ? fieldHintId(htmlFor) : undefined;
  const control = describedBy && isValidElement<{ id?: string; "aria-describedby"?: string; "aria-invalid"?: boolean }>(children) &&
    children.props.id === htmlFor && !children.props["aria-describedby"]
    ? cloneElement(children, { "aria-describedby": describedBy, ...(error ? { "aria-invalid": true } : {}) })
    : children;
  return (
    <div className={cn(styles.shrinkable, className)}>
      <Label htmlFor={htmlFor}>
        {label}
        {optional && <span className={styles.optional}>(opsionale)</span>}
      </Label>
      {control}
      {hint && !error && <p id={fieldHintId(htmlFor)} className={styles.hint}>{hint}</p>}
      {error && <p id={fieldErrorId(htmlFor)} className={styles.error} role="alert">{error}</p>}
    </div>
  );
}

const alertVariants = variants(styles.alert, {
  variants: {
    tone: {
      info: styles.alertInfo,
      success: styles.alertSuccess,
      warning: styles.alertWarning,
      danger: styles.alertDanger,
    },
  },
  defaultVariants: { tone: "info" },
});

export function Alert({
  className,
  tone,
  ...props
}: ComponentProps<"div"> & VariantProps<typeof alertVariants>) {
  return <div className={cn(alertVariants({ tone }), className)} {...props} />;
}

export function Skeleton({ className, ...props }: ComponentProps<"div">) {
  return <div className={cn(styles.skeleton, className)} aria-hidden="true" {...props} />;
}

export function PageHeader({
  title,
  description,
  eyebrow,
  actions,
  className,
}: {
  title: ReactNode;
  description?: ReactNode;
  eyebrow?: ReactNode;
  actions?: ReactNode;
  className?: string;
}) {
  return (
    <div className={cn(styles.pageHeader, className)}>
      <div className={styles.shrinkable}>
        {eyebrow && <div className={styles.eyebrow}>{eyebrow}</div>}
        <h1 className={styles.pageTitle}>{title}</h1>
        {description && <p className={styles.pageDescription}>{description}</p>}
      </div>
      {actions && <div className={styles.pageActions}>{actions}</div>}
    </div>
  );
}

export function EmptyState({
  icon,
  title,
  description,
  action,
  className,
  as: Heading = "h2",
}: {
  icon?: ReactNode;
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
  className?: string;
  as?: "h1" | "h2" | "h3";
}) {
  return (
    <div className={cn(styles.empty, className)}>
      {icon && <div className={styles.emptyIcon}>{icon}</div>}
      <Heading className={styles.emptyTitle}>{title}</Heading>
      {description && <p className={styles.emptyDescription}>{description}</p>}
      {action && <div className={styles.emptyActions}>{action}</div>}
    </div>
  );
}

export function Stat({ label, value, hint, className }: { label: ReactNode; value: ReactNode; hint?: ReactNode; className?: string }) {
  return (
    <div className={cn(styles.stat, className)}>
      <div className={styles.statLabel}>{label}</div>
      <div className={styles.statValue}>{value}</div>
      {hint && <div className={styles.statHint}>{hint}</div>}
    </div>
  );
}

export function Divider({ className }: { className?: string }) {
  return <hr className={cn(styles.divider, className)} />;
}
