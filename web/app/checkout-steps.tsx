import Link from "next/link";
import { Check } from "@/components/icons";
import { cn } from "@/lib/cn";
import styles from "./checkout-steps.module.css";

const steps = [
  { label: "Shporta", href: "/cart" },
  { label: "Të dhënat dhe pagesa", href: "/checkout" },
  { label: "Konfirmimi", href: null },
];

/** Progress indicator shared by cart, checkout and order confirmation. */
export default function CheckoutSteps({ current }: { current: 1 | 2 | 3 }) {
  return (
    <nav aria-label="Hapat e porosisë">
      <ol className={styles.steps}>
        {steps.map((step, index) => {
          const number = index + 1;
          const done = number < current;
          const active = number === current;
          const content = (
            <>
              <span
                className={cn(
                  styles.marker,
                  done && styles.markerDone,
                  active && styles.markerCurrent,
                  !done && !active && styles.markerUpcoming,
                )}
                aria-hidden="true"
              >
                {done ? <Check className={styles.markerIcon} strokeWidth={3} /> : number}
              </span>
              <span className={cn(styles.label, active ? styles.labelCurrent : styles.labelOther, !active && styles.labelWide)}>{step.label}</span>
            </>
          );
          return (
            <li key={step.label} className={styles.step} aria-current={active ? "step" : undefined}>
              {index > 0 && <span className={cn(styles.connector, done || active ? styles.connectorDone : styles.connectorTodo)} aria-hidden="true" />}
              {done && step.href ? (
                <Link href={step.href} className={styles.stepLink}>{content}</Link>
              ) : (
                <span className={styles.stepContent}>{content}</span>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
