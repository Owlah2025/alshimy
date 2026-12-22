import Link from "next/link";
import { LessonDot } from "@/components/public/lesson-dot";
import type { LessonRow as Row } from "@/lib/api/public-types";
import { shortLength } from "@/lib/formatters/count";
import { formatLessonDate } from "@/lib/formatters/lesson-date";
import { lessonHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";

const words = strings.public.lesson;

/** «3 مارس · 38 د · فيديو وصوت»; what is not known is left out. */
function facts(lesson: Row, today: string): string {
  const kind = lesson.has_video ? (lesson.has_audio ? words.both : words.video) : lesson.has_audio ? words.audio : null;
  return [formatLessonDate(lesson.recorded_at, today), lesson.duration_sec === null ? null : shortLength(lesson.duration_sec), kind]
    .filter(Boolean)
    .join(" · ");
}

/** The lessons of a series, on its page (SeriesDetail artboard). */
export function LessonRows({ seriesSlug, lessons, today }: { seriesSlug: string; lessons: Row[]; today: string }) {
  return (
    <ul className="overflow-hidden rounded-lg border border-border bg-card">
      {lessons.map((lesson) => (
        <li key={lesson.id} className="border-b border-table-line last:border-b-0">
          <Link
            href={lessonHref(seriesSlug, lesson.number)}
            prefetch={false}
            className="flex items-center gap-3 px-3.5 py-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring lg:px-4 lg:py-3.5"
          >
            <LessonDot number={lesson.number} />
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="text-[15px] font-semibold leading-[1.6] lg:text-base">{lesson.title}</span>
              <span className="text-caption text-muted-foreground">{facts(lesson, today)}</span>
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
