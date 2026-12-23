import { Badge } from "@/components/ui/badge";
import type { SeriesCard } from "@/lib/api/public-types";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/** The band stays navy in the dark theme, so what is on it keeps its light colours too. */
const onBand = {
  ongoing: "bg-sh-gold-50 text-sh-gold-700",
  completed: "bg-sh-success-soft text-sh-success dark:text-sh-success",
};

/** جارية or مكتملة, on a series' band (Series and SeriesDetail artboards). */
export function StatusBadge({ status, className }: { status: SeriesCard["status"]; className?: string }) {
  return (
    <Badge variant={status} size="sm" className={cn("shrink-0", onBand[status], className)}>
      {strings.public.series.status[status]}
    </Badge>
  );
}
