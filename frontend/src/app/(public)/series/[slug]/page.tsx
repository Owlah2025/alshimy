import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { FileText } from "lucide-react";
import { EmptyState } from "@/components/common/empty-state";
import { PlayIcon } from "@/components/player/icons";
import { JsonLd } from "@/components/public/json-ld";
import { LessonRows } from "@/components/public/lesson-row";
import { PageMain } from "@/components/public/page-main";
import { otherPages, Pager } from "@/components/public/pager";
import { PatternBand } from "@/components/public/pattern-band";
import { seriesFacts } from "@/components/public/series-card";
import { ShareMenu } from "@/components/public/share-menu";
import { SortButton } from "@/components/public/sort-button";
import { StatusBadge } from "@/components/public/status-badge";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { readLessonNumbers, readLessons, readSeries } from "@/lib/api/public";
import { pageParam, publicPath, textParam, type QueryValue } from "@/lib/api/public-params";
import { formatLessonDate } from "@/lib/formatters/lesson-date";
import { todayInCairo } from "@/lib/formatters/relative-day";
import { absoluteUrl, lessonHref, seriesHref } from "@/lib/public-links";
import { breadcrumbData, seriesData } from "@/lib/seo/json-ld";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

type Props = { params: Promise<{ slug: string }>; searchParams: Promise<Record<string, QueryValue>> };

const words = strings.public.series;
const NEWEST = "newest";

export async function generateMetadata({ params, searchParams }: Props): Promise<Metadata> {
  const [series, site, query] = await Promise.all([readSeries((await params).slug), getSite(), searchParams]);
  const page = pageParam(query.page) ?? 1;
  return pageMetadata(site, {
    title: series.title,
    // Another page of the lessons is another page to a search engine; another order is not.
    path: page > 1 ? `${seriesHref(series.slug)}?page=${page}` : seriesHref(series.slug),
    description: series.description,
    image: series.share_image_url,
  });
}

/** `/series/{slug}` (SeriesDetail artboard, without the exam card until 005). */
export default async function SeriesPage({ params, searchParams }: Props) {
  const [{ slug }, query] = await Promise.all([params, searchParams]);
  const newestFirst = textParam(query.order) === NEWEST;
  const order = newestFirst ? NEWEST : "";
  const [series, lessons, site] = await Promise.all([
    readSeries(slug),
    readLessons(slug, { order, page: pageParam(query.page) ?? notFound() }),
    getSite(),
  ]);
  const numbers = lessons.total > lessons.page_size ? (await readLessonNumbers(slug)).map((lesson) => lesson.number) : [];
  if (newestFirst) numbers.reverse();

  const today = todayInCairo();
  const path = seriesHref(series.slug);
  const href = (view: { order: string; page?: number | "" }) => publicPath(["series", series.slug], view);
  const award = words.award[series.award_type];
  const facts = seriesFacts(series);
  if (series.last_lesson_on) facts.push(words.lastLesson(formatLessonDate(series.last_lesson_on, today)));

  return (
    <>
      <JsonLd
        things={[
          seriesData(site, series, path),
          breadcrumbData([
            { name: strings.layout.items.series, path: "/series" },
            { name: series.title, path },
          ]),
        ]}
      />
      <PatternBand
        back={{ href: "/series", label: strings.public.back }}
        action={
          <ShareMenu
            title={series.title}
            url={absoluteUrl(path)}
            className="flex size-11 items-center justify-center rounded-md text-sh-ivory focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300 [&_svg]:size-5"
          >
            <span className="sr-only">{words.share}</span>
          </ShareMenu>
        }
      >
        <div className="flex flex-wrap gap-2">
          <StatusBadge status={series.status} />
          {award ? (
            <Badge variant="award" size="sm" className="border-sh-gold-500 text-sh-gold-300">
              {award}
            </Badge>
          ) : null}
        </div>
        <h1 className="mt-3 text-h1 text-white lg:text-display">{series.title}</h1>
        <p className="mt-1 text-small text-on-navy-muted lg:text-[15px]">{facts.join(" · ")}</p>
        {series.first_number !== null || series.matn ? (
          <div className="mt-4 flex flex-wrap gap-2.5">
            {series.first_number !== null ? (
              <Button asChild variant="gold" className="flex-1 text-[15px] focus-visible:ring-sh-gold-300 lg:flex-none lg:px-8">
                <Link href={lessonHref(series.slug, series.first_number)}>
                  <PlayIcon size={16} />
                  {words.start(series.first_number)}
                </Link>
              </Button>
            ) : null}
            {series.matn ? (
              <a
                href={series.matn.url}
                className="flex min-h-[46px] items-center gap-1.5 rounded-md border border-sh-ivory/40 px-3.5 text-sm font-medium text-sh-ivory hover:border-sh-ivory focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300"
              >
                <FileText className="size-[18px]" strokeWidth={1.75} aria-hidden />
                {words.matn}
              </a>
            ) : null}
          </div>
        ) : null}
      </PatternBand>
      <PageMain className="pt-4 lg:pt-8">
        {series.description ? (
          <p className="max-w-[760px] whitespace-pre-line text-[15px] leading-[1.8] text-sh-ink-600 dark:text-muted-foreground lg:text-[17px] lg:leading-[1.9]">
            {series.description}
          </p>
        ) : null}
        <div className="mt-5 flex items-center justify-between lg:mt-8">
          <h2 className="text-h2 text-heading">{words.lessons}</h2>
          {lessons.total > 1 ? (
            <SortButton
              href={href({ order: newestFirst ? "" : NEWEST })}
              label={newestFirst ? words.oldestFirst : words.newestFirst}
            />
          ) : null}
        </div>
        {lessons.total > 0 ? (
          <div className="mt-1.5">
            <LessonRows seriesSlug={series.slug} lessons={lessons.data} today={today} />
            <Pager
              label={words.morePages}
              pages={otherPages(lessons, (page, from, to) => ({
                label: words.range(numbers[from - 1], numbers[to - 1]),
                href: href({ order, page }),
              }))}
            />
          </div>
        ) : (
          <EmptyState
            className="mt-3"
            headingLevel={3}
            title={words.noLessons}
            action={
              <Button asChild variant="secondary" size="sm">
                <Link href="/series">{strings.public.library.showAll}</Link>
              </Button>
            }
          />
        )}
      </PageMain>
    </>
  );
}
