import Link from "next/link";
import { Check } from "@/components/icons";
import { cn } from "@/lib/cn";

const steps = [
  { label: "Shporta", href: "/cart" },
  { label: "Të dhënat dhe pagesa", href: "/checkout" },
  { label: "Konfirmimi", href: null },
];

/** Progress indicator shared by cart, checkout and order confirmation. */
export default function CheckoutSteps({ current }: { current: 1 | 2 | 3 }) {
  return (
    <nav aria-label="Hapat e porosisë">
      <ol className="flex items-center gap-2 text-[13px] sm:gap-3">
        {steps.map((step, index) => {
          const number = index + 1;
          const done = number < current;
          const active = number === current;
          const content = (
            <>
              <span
                className={cn(
                  "tabular grid size-6 shrink-0 place-items-center rounded-full text-[12px] font-bold",
                  done && "bg-success-600 text-white",
                  active && "bg-brand-700 text-white",
                  !done && !active && "border border-line-strong bg-surface text-muted",
                )}
                aria-hidden="true"
              >
                {done ? <Check className="size-3.5" strokeWidth={3} /> : number}
              </span>
              <span className={cn("whitespace-nowrap", active ? "font-semibold text-ink" : "text-muted", !active && "hidden sm:inline")}>{step.label}</span>
            </>
          );
          return (
            <li key={step.label} className="flex items-center gap-2 sm:gap-3" aria-current={active ? "step" : undefined}>
              {index > 0 && <span className={cn("h-px w-6 sm:w-10", done || active ? "bg-brand-600" : "bg-line-strong")} aria-hidden="true" />}
              {done && step.href ? (
                <Link href={step.href} className="flex items-center gap-2 hover:underline">{content}</Link>
              ) : (
                <span className="flex items-center gap-2">{content}</span>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
