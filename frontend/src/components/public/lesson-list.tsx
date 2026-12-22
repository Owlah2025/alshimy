"use client";

import * as React from "react";
import Link from "next/link";
import { useSeriesProgress } from "@/components/player/use-listening";
import { HeardBar } from "@/components/public/heard-bar";
import { LessonDot } from "@/components/public/lesson-dot";
import type { LessonRow } from "@/lib/api/public-types";
import { shortLength } from "@/lib/formatters/count";
import { lessonHref, seriesHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The series beside the player from 1024px (LessonDesktop artboard): the lessons around the open one,
 * scrolled to it, and a link to all of them when there are more.
 */
export function LessonList({
  series,
  lessons,
  current,
}: {
  series: { id: string; slug: string; title: string; lesson_count: number };
  lessons: LessonRow[];
  current: number;
}) {
  const progress = useSeriesProgress(series);
  const box = React.useRef<HTMLUListElement>(null);
  React.useEffect(() => {
    const row = box.current?.querySelector<HTMLElement>('[aria-current="page"]');
    if (!box.current || !row) return;
    // Only the list moves, not the page, and only for a lesson out of sight. The one before it stays above.
    if (row.offsetTop + row.offsetHeight > box.current.clientHeight) box.current.scrollTop = row.offsetTop - row.offsetHeight;
  }, [current]);

  return (
    <section aria-label={strings.public.series.lessons} className="overflow-hidden rounded-lg border border-border bg-card">
      <div className="border-b border-table-line px-4 pb-3 pt-4">
        <h2 className="text-h2 text-heading">
          <Link
            href={seriesHref(series.slug)}
            className="rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {series.title}
          </Link>
        </h2>
        <HeardBar progress={progress} words={strings.public.lesson.heardOf} className="mt-2" />
      </div>
      <ul ref={box} className="relative max-h-[440px] overflow-y-auto">
        {lessons.map((lesson) => {
          const open = lesson.number === current;
          return (
            <li key={lesson.id} className="border-b border-table-line last:border-b-0">
              <Link
                href={lessonHref(series.slug, lesson.number)}
                prefetch={false}
                aria-current={open ? "page" : undefined}
                className={cn(
                  "flex items-center gap-3 px-4 py-2.5 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                  open ? "bg-badge-ongoing font-semibold" : "hover:bg-accent",
                )}
              >
                <LessonDot small id={lesson.id} number={lesson.number} current={open} />
                <span className="min-w-0 flex-1">{lesson.title}</span>
                {lesson.duration_sec === null ? null : (
                  <span className="shrink-0 text-xs font-normal text-muted-foreground">{shortLength(lesson.duration_sec)}</span>
                )}
              </Link>
            </li>
          );
        })}
      </ul>
      {series.lesson_count > lessons.length ? (
        <Link
          href={seriesHref(series.slug)}
          prefetch={false}
          className="flex min-h-11 items-center justify-center border-t border-table-line text-sm font-medium text-primary hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
        >
          {strings.public.lesson.wholeSeries}
        </Link>
      ) : null}
    </section>
  );
}
