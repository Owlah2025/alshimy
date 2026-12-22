import { cn } from "@/lib/utils";

/** The number of a lesson in its circle (SeriesDetail artboard 32px, LessonDesktop artboard 28px). */
export function LessonDot({ number, current = false, small = false }: { number: number; current?: boolean; small?: boolean }) {
  return (
    <span
      className={cn(
        "flex shrink-0 items-center justify-center rounded-full border-[1.5px] font-semibold",
        small ? "size-7 text-xs" : "size-8 text-caption",
        current
          ? "border-sh-gold-500 bg-badge-ongoing text-badge-ongoing-foreground"
          : "border-input bg-card text-muted-foreground",
      )}
    >
      {number}
    </span>
  );
}
