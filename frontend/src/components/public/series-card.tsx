import Link from "next/link";
import { StatusBadge } from "@/components/public/status-badge";
import { Card } from "@/components/ui/card";
import type { SeriesCard as Series } from "@/lib/api/public-types";
import { shownAward } from "@/lib/awards";
import { countOf, totalLength } from "@/lib/formatters/count";
import { seriesHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";

/** «حديث · 42 درسًا · 31 ساعة»; the hours are left out while a lesson's length is not known (Q13). */
export function seriesFacts(series: Series): string[] {
  const facts = [series.category.name, countOf(series.lesson_count, "lesson")];
  if (series.total_duration_sec !== null) facts.push(totalLength(series.total_duration_sec));
  return facts;
}

/** One card in a row on a phone, two on a tablet, and as many as fit from 1024px. */
export const seriesGrid = "grid gap-3 md:grid-cols-2 lg:grid-cols-[repeat(auto-fill,minmax(260px,1fr))] lg:gap-5";

/**
 * A series in a list: the Series artboard's card, and from 1024px the taller one of HomeDesktop, with
 * its badge above the title. `heading` is one level under the title that the list stands under.
 */
export function SeriesCard({ series, heading: Heading = "h2" }: { series: Series; heading?: "h2" | "h3" }) {
  const award = strings.public.series.award[shownAward(series.award_type)];
  return (
    <Card asChild interactive>
      <Link href={seriesHref(series.slug)} prefetch={false} className="block">
        <span className="bg-pattern flex min-h-[116px] items-end justify-between gap-3 px-3.5 py-3 lg:min-h-[182px] lg:flex-col-reverse lg:items-start lg:p-4">
          {/* The clamp cuts at the box, so the box leaves room for what Amiri draws over and under its line. */}
          <Heading className="-my-2 line-clamp-2 min-w-0 py-2 font-display text-h2 font-bold text-white lg:text-[26px] lg:leading-[1.3]">
            {series.title}
          </Heading>
          <StatusBadge status={series.status} />
        </span>
        <span className="flex items-center justify-between gap-3 px-3.5 py-2.5 lg:px-4 lg:py-3.5">
          <span className="text-caption text-muted-foreground lg:text-sm">{seriesFacts(series).join(" · ")}</span>
          {award ? (
            <span className="shrink-0 text-xs font-semibold text-badge-award-foreground">{award}</span>
          ) : null}
        </span>
      </Link>
    </Card>
  );
}
