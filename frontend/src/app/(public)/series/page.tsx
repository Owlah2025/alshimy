import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { EmptyState } from "@/components/common/empty-state";
import { FilterChips } from "@/components/public/filter-chips";
import { LibraryTabs } from "@/components/public/library-tabs";
import { PageHeader } from "@/components/public/page-header";
import { PageMain } from "@/components/public/page-main";
import { otherPages, Pager } from "@/components/public/pager";
import { SeriesCard, seriesGrid } from "@/components/public/series-card";
import { SortButton } from "@/components/public/sort-button";
import { Button } from "@/components/ui/button";
import { readCategories, readSeriesList } from "@/lib/api/public";
import { pageParam, publicPath, textParam, type QueryValue } from "@/lib/api/public-params";
import { countOf } from "@/lib/formatters/count";
import { listPath, pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

type Props = { searchParams: Promise<Record<string, QueryValue>> };

const words = strings.public.library;
const statuses = ["ongoing", "completed"] as const;

export async function generateMetadata({ searchParams }: Props): Promise<Metadata> {
  const { category, status, sort, page } = await searchParams;
  return pageMetadata(await getSite(), { title: strings.layout.items.series, path: listPath("/series", page, category || status || sort) });
}

/** `/series` (Series artboard, first tab). The address holds the whole view (FR-014). */
export default async function SeriesListPage({ searchParams }: Props) {
  const query = await searchParams;
  const view = { category: textParam(query.category), status: textParam(query.status), sort: textParam(query.sort) };
  const [list, categories] = await Promise.all([
    readSeriesList({ ...view, page: pageParam(query.page) ?? notFound() }),
    readCategories(),
  ]);
  const href = (change: Partial<typeof view> & { page?: number | "" }) => publicPath(["series"], { ...view, ...change });
  const byTitle = view.sort === "title";

  return (
    <>
      <PageHeader title={words.title}>
        <LibraryTabs active="series" />
      </PageHeader>
      <PageMain>
        <FilterChips
          wide
          label={words.categories}
          chips={[
            { label: words.all, href: href({ category: "" }), active: view.category === "" },
            ...categories
              .filter((category) => category.series_count > 0)
              .map(({ name, slug }) => ({ label: name, href: href({ category: slug }), active: slug === view.category })),
          ]}
        />
        <div className="mt-2 flex items-center justify-between gap-3">
          <FilterChips
            label={words.status}
            chips={statuses.map((status) => ({
              label: strings.public.series.status[status],
              href: href({ status: view.status === status ? "" : status }),
              active: view.status === status,
            }))}
          />
          <SortButton
            href={href({ sort: byTitle ? "" : "title" })}
            label={byTitle ? words.sortByLatest : words.sortByTitle}
          />
        </div>
        {list.total > 0 ? (
          <>
            <p className="mb-2.5 mt-1.5 text-caption text-muted-foreground">{countOf(list.total, "series")}</p>
            <div className={seriesGrid}>
              {list.data.map((series) => (
                <SeriesCard key={series.id} series={series} />
              ))}
            </div>
            <Pager
              label={words.morePages}
              pages={otherPages(list, (page, from, to) => ({ label: words.range(from, to), href: href({ page }) }))}
            />
          </>
        ) : (
          <EmptyState
            className="mt-3"
            headingLevel={2}
            title={view.category || view.status ? words.noMatch : words.empty}
            action={
              <Button asChild variant="secondary" size="sm">
                {view.category || view.status ? (
                  <Link href="/series">{words.showAll}</Link>
                ) : (
                  <Link href="/">{strings.notFound.home}</Link>
                )}
              </Button>
            }
          />
        )}
      </PageMain>
    </>
  );
}
