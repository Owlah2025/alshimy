import type { SeriesProgress } from "@/lib/player/series-progress";
import { cn } from "@/lib/utils";

/** How much of a series this device heard (SeriesDetail and LessonDesktop artboards); nothing before the first lesson. */
export function HeardBar({
  progress,
  words,
  className,
}: {
  progress: SeriesProgress | null;
  words: (heard: number, total: number) => string;
  className?: string;
}) {
  if (!progress || progress.heard === 0) return null;
  const { heard, total } = progress;
  return (
    <div className={cn("flex items-center gap-2.5", className)} data-testid="heard-bar">
      <span aria-hidden className="h-1.5 flex-1 overflow-hidden rounded-pill bg-border">
        <span className="block h-full rounded-pill bg-primary" style={{ width: `${(heard / total) * 100}%` }} />
      </span>
      <span className="text-caption text-muted-foreground">{words(heard, total)}</span>
    </div>
  );
}
