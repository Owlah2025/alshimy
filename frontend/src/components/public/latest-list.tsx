import { RecordingList, RecordingRow } from "@/components/public/recording-row";
import type { LatestRow } from "@/lib/api/public-types";
import { mediaKind } from "@/lib/formatters/media-kind";
import { relativeDay } from "@/lib/formatters/relative-day";
import { lectureHref, lessonHref } from "@/lib/public-links";

/** آخر الدروس: lessons and standalone items together, by the day they were given (Main and HomeDesktop artboards). */
export function LatestList({ rows, today }: { rows: LatestRow[]; today: string }) {
  return (
    <RecordingList className="mt-2.5 lg:mt-3.5">
      {rows.map((row) => (
        <RecordingRow
          key={row.id}
          href={row.kind === "lesson" ? lessonHref(row.series.slug, row.number) : lectureHref(row.slug)}
          title={row.title}
          facts={
            <>
              {row.kind === "lesson" ? row.series.title : row.type.name}
              <span className="hidden lg:inline"> · {relativeDay(row.recorded_at, today)}</span>
            </>
          }
          media={mediaKind(row)}
          seconds={row.duration_sec}
        />
      ))}
    </RecordingList>
  );
}
