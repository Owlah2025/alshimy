import Link from "next/link";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import type { SeriesCard } from "@/lib/api/public-types";
import { countOf } from "@/lib/formatters/count";
import { relativeDay } from "@/lib/formatters/relative-day";
import { seriesHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.home;

/** «شرح كتاب التوحيد» → «كتاب التوحيد», as the small cover of the Main artboard shortens it. */
export function coverTitle(title: string): string {
  return title.replace(/^(شرح|تفسير)\s+(?=\S)/, "");
}

/**
 * السلاسل الجارية: rows with a small cover on a phone (Main artboard), two of them, and four cards from
 * 1024px (HomeDesktop artboard).
 */
export function OngoingList({ series, today }: { series: SeriesCard[]; today: string }) {
  return (
    <ul className="mt-3 grid gap-3 md:grid-cols-2 lg:mt-[18px] lg:grid-cols-4 lg:gap-5">
      {series.map((one, index) => {
        const last = one.last_lesson_on ? strings.public.series.lastLesson(relativeDay(one.last_lesson_on, today)) : null;
        const lessons = countOf(one.lesson_count, "lesson");
        return (
          <li key={one.id} className={cn(index >= 2 && "hidden lg:block")}>
            <Card asChild interactive>
              <Link href={seriesHref(one.slug)} prefetch={false} className="flex h-full gap-3 p-3 lg:flex-col lg:gap-0 lg:p-0">
                <span aria-hidden className="bg-pattern flex size-[76px] shrink-0 items-center justify-center rounded-md px-2.5 lg:hidden">
                  <span className="line-clamp-3 text-center font-display text-[15px] font-bold leading-[1.3] text-sh-gold-300">
                    {coverTitle(one.title)}
                  </span>
                </span>
                <span className="flex min-w-0 flex-col gap-1 lg:contents">
                  <span className="flex items-center gap-1.5 lg:hidden">
                    <Badge variant="ongoing" size="sm" className="px-2 py-0.5">
                      {words.ongoing}
                    </Badge>
                    <span className="text-xs text-muted-foreground">{one.category.name}</span>
                  </span>
                  <span className="lg:bg-pattern text-title font-semibold text-heading lg:flex lg:min-h-[182px] lg:flex-col lg:justify-between lg:p-4">
                    <Badge variant="ongoing" size="sm" className="hidden self-start bg-sh-gold-50 text-sh-gold-700 lg:inline-flex">
                      {words.ongoing}
                    </Badge>
                    <h3 className="line-clamp-2 font-body text-title font-semibold lg:-my-2 lg:py-2 lg:font-display lg:text-[26px] lg:font-bold lg:leading-[1.3] lg:text-white">
                      {one.title}
                    </h3>
                  </span>
                  <span className="text-caption text-muted-foreground lg:hidden">{[lessons, last].filter(Boolean).join(" · ")}</span>
                  <span className="hidden flex-col gap-0.5 px-4 py-3.5 text-sm lg:flex">
                    <span className="text-muted-foreground">{`${one.category.name} · ${lessons}`}</span>
                    <span className="font-medium text-primary">{last}</span>
                  </span>
                </span>
              </Link>
            </Card>
          </li>
        );
      })}
    </ul>
  );
}
