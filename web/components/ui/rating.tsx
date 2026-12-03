import { Star } from "@/components/icons";
import { cn } from "@/lib/cn";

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
      className={cn("relative inline-flex shrink-0", className)}
      role="img"
      aria-label={`Vlerësimi ${clamped.toLocaleString("sq", { maximumFractionDigits: 1 })} nga 5`}
    >
      <span className="flex text-line-strong" aria-hidden="true">
        {Array.from({ length: 5 }, (_, index) => (
          <Star key={index} width={size} height={size} className="fill-current" strokeWidth={0} />
        ))}
      </span>
      <span
        className="absolute inset-y-0 left-0 flex overflow-hidden text-star"
        style={{ width: `${(clamped / 5) * 100}%` }}
        aria-hidden="true"
      >
        {Array.from({ length: 5 }, (_, index) => (
          <Star key={index} width={size} height={size} className="shrink-0 fill-current" strokeWidth={0} />
        ))}
      </span>
    </span>
  );
}
