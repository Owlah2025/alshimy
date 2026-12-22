import Link from "next/link";
import { PlayIcon } from "@/components/player/icons";
import type { LatestRow } from "@/lib/api/public-types";
import { shortLength } from "@/lib/formatters/count";
import { mediaKind } from "@/lib/formatters/media-kind";
import { relativeDay } from "@/lib/formatters/relative-day";
import { lectureHref, lessonHref } from "@/lib/public-links";

/** آخر الدروس: lessons and standalone items together, by the day they were given (Main and HomeDesktop artboards). */
export function LatestList({ rows, today }: { rows: LatestRow[]; today: string }) {
  return (
    <ul className="mt-2.5 overflow-hidden rounded-lg border border-border bg-card lg:mt-3.5">
      {rows.map((row) => (
        <li key={row.id} className="border-b border-table-line last:border-b-0">
          <Link
            href={row.kind === "lesson" ? lessonHref(row.series.slug, row.number) : lectureHref(row.slug)}
            prefetch={false}
            className="flex items-center gap-3 p-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring lg:gap-3.5 lg:px-[18px] lg:py-3.5"
          >
            <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-badge-category text-badge-category-foreground lg:size-11">
              <PlayIcon size={16} />
            </span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="text-[15px] font-semibold leading-[1.6] lg:text-base">{row.title}</span>
              <span className="text-caption text-muted-foreground lg:text-sm">
                {row.kind === "lesson" ? row.series.title : row.type.name}
                <span className="hidden lg:inline"> · {relativeDay(row.recorded_at, today)}</span>
              </span>
            </span>
            <span className="hidden text-sm text-muted-foreground lg:inline">{mediaKind(row)}</span>
            {row.duration_sec === null ? null : (
              <span className="shrink-0 text-end text-caption text-muted-foreground lg:w-[52px] lg:text-sm">{shortLength(row.duration_sec)}</span>
            )}
          </Link>
        </li>
      ))}
    </ul>
  );
}
