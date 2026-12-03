import { Star } from "@/components/icons";
import { cn } from "@/lib/cn";
import styles from "./rating.module.css";

export function RatingStars({
  value,
  size = 14,
  className,
}: {
  value: number;
  size?: number;
  className?: string;
}) {
  const clamped = Math.max(0, Math.min(5, value));
  return (
    <span
      className={cn(styles.rating, className)}
      role="img"
      aria-label={`Vlerësimi ${clamped.toLocaleString("sq", { maximumFractionDigits: 1 })} nga 5`}
    >
      <span className={styles.empty} aria-hidden="true">
        {Array.from({ length: 5 }, (_, index) => (
          <Star key={index} width={size} height={size} className={styles.star} strokeWidth={0} />
        ))}
      </span>
      <span
        className={styles.filled}
        style={{ width: `${(clamped / 5) * 100}%` }}
        aria-hidden="true"
      >
        {Array.from({ length: 5 }, (_, index) => (
          <Star key={index} width={size} height={size} className={styles.filledStar} strokeWidth={0} />
        ))}
      </span>
    </span>
  );
}
