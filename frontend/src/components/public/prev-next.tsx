import Link from "next/link";
import type { LessonRow } from "@/lib/api/public-types";
import { lessonHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.lesson;

/** The previous and the next public lesson (Lesson and LessonDesktop artboards). */
export function PrevNext({ seriesSlug, previous, next }: { seriesSlug: string; previous: LessonRow | null; next: LessonRow | null }) {
  const neighbours = [
    { lesson: previous, label: words.previous, className: "" },
    { lesson: next, label: words.next, className: "col-start-2 text-end" },
  ];
  return (
    <div className="grid grid-cols-2 gap-2.5 lg:gap-3.5">
      {neighbours.map(({ lesson, label, className }) =>
        lesson ? (
          <Link
            key={label}
            href={lessonHref(seriesSlug, lesson.number)}
            prefetch={false}
            className={cn(
              "flex flex-col gap-0.5 rounded-[10px] border border-border bg-card p-3 hover:border-input focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:gap-0 lg:rounded-lg lg:p-4",
              className,
            )}
          >
            <span className="text-xs text-muted-foreground lg:text-caption">{label}</span>
            <span className="text-sm font-semibold lg:text-base">{lesson.title}</span>
          </Link>
        ) : null,
      )}
    </div>
  );
}
