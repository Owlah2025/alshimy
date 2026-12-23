import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { EmptyState } from "@/components/common/empty-state";
import { FilterChips } from "@/components/public/filter-chips";
import { LectureRow } from "@/components/public/lecture-row";
import { LibraryTabs } from "@/components/public/library-tabs";
import { PageHeader } from "@/components/public/page-header";
import { PageMain } from "@/components/public/page-main";
import { otherPages, Pager } from "@/components/public/pager";
import { RecordingList } from "@/components/public/recording-row";
import { Button } from "@/components/ui/button";
import { readLectures } from "@/lib/api/public";
import { pageParam, publicPath, textParam, type QueryValue } from "@/lib/api/public-params";
import type { Term } from "@/lib/api/public-types";
import { todayInCairo } from "@/lib/formatters/relative-day";
import { listPath, pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

type Props = { searchParams: Promise<Record<string, QueryValue>> };

const words = strings.public.lectures;
const { title, categories } = strings.public.library;

export async function generateMetadata({ searchParams }: Props): Promise<Metadata> {
  const { type, category, page } = await searchParams;
  return pageMetadata(await getSite(), { title: strings.layout.items.lecturesLong, path: listPath("/lectures", page, type || category) });
}

/** `/lectures` (Series artboard, second tab; the علم filter is D1). The address holds the whole view (FR-014). */
export default async function LecturesPage({ searchParams }: Props) {
  const query = await searchParams;
  const view = { type: textParam(query.type), category: textParam(query.category) };
  const list = await readLectures({ ...view, page: pageParam(query.page) ?? notFound() });
  const href = (change: Partial<typeof view> & { page?: number | "" }) => publicPath(["lectures"], { ...view, ...change });
  const chips = (filter: keyof typeof view, all: string, terms: Term[]) => [
    { label: all, href: href({ [filter]: "" }), active: view[filter] === "" },
    ...terms.map(({ name, slug }) => ({ label: name, href: href({ [filter]: slug }), active: slug === view[filter] })),
  ];
  const filtered = view.type !== "" || view.category !== "";
  const today = todayInCairo();

  return (
    <>
      <PageHeader title={title}>
        <LibraryTabs active="lectures" />
      </PageHeader>
      <PageMain>
        {list.types.length > 0 ? (
          <>
            <FilterChips wide label={words.types} chips={chips("type", words.allTypes, list.types)} />
            <FilterChips wide label={categories} chips={chips("category", words.allCategories, list.categories)} />
          </>
        ) : null}
        {list.total > 0 ? (
          <>
            <RecordingList className="mt-3">
              {list.data.map((lecture) => (
                <LectureRow key={lecture.id} lecture={lecture} today={today} />
              ))}
            </RecordingList>
            <Pager
              label={words.morePages}
              pages={otherPages(list, (page, from, to) => ({ label: words.range(from, to), href: href({ page }) }))}
            />
          </>
        ) : (
          <EmptyState
            className="mt-3"
            headingLevel={2}
            title={filtered ? words.noMatch : words.empty}
            action={
              <Button asChild variant="secondary" size="sm">
                {filtered ? <Link href="/lectures">{words.showAll}</Link> : <Link href="/">{strings.notFound.home}</Link>}
              </Button>
            }
          />
        )}
      </PageMain>
    </>
  );
}
