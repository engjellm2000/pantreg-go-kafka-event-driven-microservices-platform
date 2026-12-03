import { twMerge } from "tailwind-merge";

export type ClassValue = string | number | bigint | boolean | null | undefined | ClassValue[] | { [className: string]: unknown };

/** Joins class names, skipping falsy values; objects contribute their truthy keys. */
function join(values: ClassValue[]): string {
  const out: string[] = [];
  for (const value of values) {
    if (!value && value !== 0) continue;
    if (typeof value === "string" || typeof value === "number" || typeof value === "bigint") out.push(String(value));
    else if (Array.isArray(value)) out.push(join(value));
    else if (typeof value === "object") {
      for (const [name, on] of Object.entries(value)) if (on) out.push(name);
    }
  }
  return out.filter(Boolean).join(" ");
}

/**
 * Class names for an element. tailwind-merge lets a later class win over a
 * conflicting earlier one (a page's h-12 over a button's h-10); it leaves
 * with Tailwind.
 */
export function cn(...inputs: ClassValue[]) {
  return twMerge(join(inputs));
}

type VariantMap = Record<string, Record<string, string>>;
type VariantChoice<V extends VariantMap> = {
  [K in keyof V]?: (keyof V[K] extends "true" ? boolean : keyof V[K]) | null;
};

/**
 * A component's class names by variant (the role class-variance-authority
 * played): base classes, one class string per option of each variant,
 * defaults, and compound rules that apply when several options combine.
 */
export function variants<V extends VariantMap>(
  base: string,
  config: {
    variants: V;
    defaultVariants?: VariantChoice<V>;
    compoundVariants?: (VariantChoice<V> & { className: string })[];
  },
) {
  return (choice: VariantChoice<V> = {}) => {
    const picked = { ...config.defaultVariants, ...Object.fromEntries(Object.entries(choice).filter(([, v]) => v !== undefined)) } as VariantChoice<V>;
    const classes = [base];
    for (const name of Object.keys(config.variants) as (keyof V)[]) {
      const value = picked[name];
      if (value === undefined || value === null) continue;
      classes.push(config.variants[name][String(value)] ?? "");
    }
    for (const { className, ...rule } of config.compoundVariants ?? []) {
      if (Object.entries(rule).every(([name, value]) => picked[name as keyof V] === value)) classes.push(className);
    }
    return classes.filter(Boolean).join(" ");
  };
}

/** The props a variants() function accepts, for a component's prop types. */
export type VariantProps<F extends (...args: any[]) => string> = F extends (choice?: infer P) => string ? NonNullable<P> : never;
