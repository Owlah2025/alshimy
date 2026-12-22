import type { Metadata } from "next";
import { LectureRow } from "@/components/public/lecture-row";
import { PageHeader } from "@/components/public/page-header";
import { PageMain } from "@/components/public/page-main";
import { PageSection } from "@/components/public/page-section";
import { RecordingList } from "@/components/public/recording-row";
import { SeriesCard, seriesGrid } from "@/components/public/series-card";
import { readCategory } from "@/lib/api/public";
import { publicPath } from "@/lib/api/public-params";
import { todayInCairo } from "@/lib/formatters/relative-day";
import { categoryHref } from "@/lib/public-links";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const [category, site] = await Promise.all([readCategory((await params).slug), getSite()]);
  return pageMetadata(site, { title: category.name, path: categoryHref(category.slug) });
}

/**
 * `/category/{slug}`: the series and the standalone items of one علم (FR-011, D2). A group with nothing
 * is left out; one that is longer than its first page leads to the list that has all of it.
 */
export default async function CategoryPage({ params }: Props) {
  const category = await readCategory((await params).slug);
  const { series, lectures } = category;
  const today = todayInCairo();
  const all = (section: "series" | "lectures", total: number, shown: number) =>
    total > shown ? { href: publicPath([section], { category: category.slug }), label: strings.public.home.showAll } : undefined;

  return (
    <>
      <PageHeader title={category.name} />
      <PageMain className="flex flex-col gap-7 lg:gap-12">
        {series.length > 0 ? (
          <PageSection title={strings.layout.items.series} more={all("series", category.series_count, series.length)}>
            <div className={cn("mt-3 lg:mt-[18px]", seriesGrid)}>
              {series.map((one) => (
                <SeriesCard key={one.id} series={one} heading="h3" />
              ))}
            </div>
          </PageSection>
        ) : null}
        {lectures.length > 0 ? (
          <PageSection title={strings.public.library.lectures} more={all("lectures", category.item_count, lectures.length)}>
            <RecordingList className="mt-2.5 lg:mt-3.5">
              {lectures.map((lecture) => (
                <LectureRow key={lecture.id} lecture={lecture} today={today} />
              ))}
            </RecordingList>
          </PageSection>
        ) : null}
      </PageMain>
    </>
  );
}
