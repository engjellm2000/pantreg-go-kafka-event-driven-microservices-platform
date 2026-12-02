import { cva, type VariantProps } from "class-variance-authority";
import { cloneElement, isValidElement, type ComponentProps, type ReactNode } from "react";
import { cn } from "@/lib/cn";

export function Card({ className, ...props }: ComponentProps<"div">) {
  return <div className={cn("rounded-lg border border-line bg-surface shadow-card", className)} {...props} />;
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
    <div className={cn("flex flex-wrap items-start justify-between gap-3 border-b border-line px-5 py-4", className)}>
      <div className="min-w-0">
        <Heading className="text-base font-semibold text-ink">{title}</Heading>
        {description && <p className="mt-0.5 text-[13px] text-muted">{description}</p>}
      </div>
      {action}
    </div>
  );
}

export const badgeVariants = cva(
  "inline-flex items-center gap-1 whitespace-nowrap rounded-xs px-1.5 py-0.5 text-[11.5px] font-semibold leading-4 [&_svg]:size-3",
  {
    variants: {
      tone: {
        neutral: "bg-canvas text-ink-soft ring-1 ring-line ring-inset",
        brand: "bg-brand-50 text-brand-800",
        success: "bg-success-50 text-success-700",
        warning: "bg-warning-50 text-warning-600",
        danger: "bg-danger-50 text-danger-700",
        deal: "bg-cta-600 text-white",
        dark: "bg-ink text-white",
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
  "block w-full rounded-md border border-line-strong bg-surface px-3 text-[15px] text-ink placeholder:text-muted/80 transition-colors hover:border-ink-soft/60 focus:border-brand-600 focus:outline-none focus:ring-3 focus:ring-brand-600/15 disabled:cursor-not-allowed disabled:bg-canvas disabled:text-muted aria-invalid:border-danger-600 aria-invalid:ring-danger-600/15";

export function Input({ className, ...props }: ComponentProps<"input">) {
  return <input className={cn(fieldClass, "h-11", className)} {...props} />;
}

export function Textarea({ className, ...props }: ComponentProps<"textarea">) {
  return <textarea className={cn(fieldClass, "min-h-24 py-2.5", className)} {...props} />;
}

export function NativeSelect({ className, ...props }: ComponentProps<"select">) {
  return (
    <select
      className={cn(
        fieldClass,
        "h-11 appearance-none bg-[url('data:image/svg+xml;utf8,<svg xmlns=%22http://www.w3.org/2000/svg%22 viewBox=%220 0 24 24%22 fill=%22none%22 stroke=%22%2356667b%22 stroke-width=%222%22><path d=%22m6 9 6 6 6-6%22/></svg>')] bg-[length:18px] bg-[right_0.6rem_center] bg-no-repeat pr-9",
        className,
      )}
      {...props}
    />
  );
}

export function Label({ className, ...props }: ComponentProps<"label">) {
  return <label className={cn("mb-1.5 block text-[13px] font-semibold text-ink-soft", className)} {...props} />;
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
    <div className={cn("min-w-0", className)}>
      <Label htmlFor={htmlFor}>
        {label}
        {optional && <span className="ml-1 font-normal text-muted">(opsionale)</span>}
      </Label>
      {control}
      {hint && !error && <p id={fieldHintId(htmlFor)} className="mt-1 text-[12.5px] text-muted">{hint}</p>}
      {error && <p id={fieldErrorId(htmlFor)} className="mt-1 text-[12.5px] font-medium text-danger-600" role="alert">{error}</p>}
    </div>
  );
}

const alertVariants = cva("flex gap-3 rounded-md border px-4 py-3 text-sm [&>svg]:mt-0.5 [&>svg]:size-4 [&>svg]:shrink-0", {
  variants: {
    tone: {
      info: "border-brand-200 bg-brand-50 text-brand-900",
      success: "border-success-600/25 bg-success-50 text-success-700",
      warning: "border-warning-600/25 bg-warning-50 text-warning-600",
      danger: "border-danger-600/25 bg-danger-50 text-danger-700",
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
  return <div className={cn("animate-pulse rounded-md bg-line/70", className)} aria-hidden="true" {...props} />;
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
    <div className={cn("flex flex-wrap items-end justify-between gap-4", className)}>
      <div className="min-w-0">
        {eyebrow && <div className="mb-1 text-[13px] font-medium text-muted">{eyebrow}</div>}
        <h1 className="text-2xl font-bold tracking-tight text-ink sm:text-[28px]">{title}</h1>
        {description && <p className="mt-1 max-w-2xl text-[15px] text-muted">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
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
    <div className={cn("flex flex-col items-center px-6 py-14 text-center", className)}>
      {icon && <div className="mb-4 grid size-14 place-items-center rounded-full bg-brand-50 text-brand-700 [&_svg]:size-7">{icon}</div>}
      <Heading className="text-lg font-semibold text-ink">{title}</Heading>
      {description && <p className="mt-1 max-w-md text-sm text-muted">{description}</p>}
      {action && <div className="mt-5 flex flex-wrap justify-center gap-2">{action}</div>}
    </div>
  );
}

export function Stat({ label, value, hint, className }: { label: ReactNode; value: ReactNode; hint?: ReactNode; className?: string }) {
  return (
    <div className={cn("rounded-lg border border-line bg-surface p-4 shadow-card", className)}>
      <div className="text-[13px] font-medium text-muted">{label}</div>
      <div className="tabular mt-1 text-2xl font-bold tracking-tight text-ink">{value}</div>
      {hint && <div className="mt-0.5 text-[12.5px] text-muted">{hint}</div>}
    </div>
  );
}

export function Divider({ className }: { className?: string }) {
  return <hr className={cn("border-line", className)} />;
}
