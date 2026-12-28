import Link from "next/link";
import { EmptyState } from "@/components/common/empty-state";
import { LinkLines, type LinkLine } from "@/components/public/link-lines";
import { questionLine } from "@/components/questions/question-lines";
import { Button } from "@/components/ui/button";
import type { LatestRow, Search, SeriesResult } from "@/lib/api/public-types";
import { countOf, lessonLength } from "@/lib/formatters/count";
import { lectureHref, lessonHref, seriesHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";

const words = strings.public.search;

/** «فقه · 36 درسًا · فيها 9 دروس عن الصلاة» */
function seriesResult(series: SeriesResult, query: string): LinkLine {
  const matching = series.matching_lessons > 0 ? words.matching(countOf(series.matching_lessons, "lesson"), query) : null;
  return {
    id: series.id,
    href: seriesHref(series.slug),
    title: series.title,
    facts: [series.category.name, countOf(series.lesson_count, "lesson"), matching],
  };
}

/** «شرح متن أبي شجاع · الدرس 11», or «موعظة · 22 دقيقة» for a standalone item. */
function lessonResult(row: LatestRow): LinkLine {
  const { id, title } = row;
  if (row.kind === "lesson") {
    return { id, title, href: lessonHref(row.series.slug, row.number), facts: [row.series.title, strings.public.lesson.number(row.number)] };
  }
  return { id, title, href: lectureHref(row.slug), facts: [row.type.name, row.duration_sec === null ? null : lessonLength(row.duration_sec)] };
}

function ResultGroup({ title, total, results }: { title: string; total: number; results: LinkLine[] }) {
  if (results.length === 0) return null;
  return (
    <section className="mt-3.5 lg:mt-6">
      <h2 className="mb-2 font-body text-sm font-semibold text-muted-foreground">
        {title} <span className="font-normal">({total})</span>
      </h2>
      <LinkLines lines={results} />
      {total > results.length ? (
        <p className="mt-2 text-caption text-muted-foreground">{words.first(countOf(results.length, "result"))}</p>
      ) : null}
    </section>
  );
}

/** What a search found, in the groups of the Search artboard. */
export function SearchResults({ search: { query, series, lessons, questions } }: { search: Search }) {
  if (series.total + lessons.total + questions.total === 0) {
    return (
      <EmptyState
        className="mt-3.5"
        headingLevel={2}
        title={words.none(query)}
        description={words.noneBody}
        action={
          <Button asChild variant="secondary" size="sm">
            <Link href="/series">{strings.public.library.showAll}</Link>
          </Button>
        }
      />
    );
  }
  return (
    <>
      <ResultGroup title={words.series} total={series.total} results={series.data.map((one) => seriesResult(one, query))} />
      <ResultGroup title={words.lessons} total={lessons.total} results={lessons.data.map(lessonResult)} />
      <ResultGroup title={words.questions} total={questions.total} results={questions.data.map(questionLine)} />
    </>
  );
}
