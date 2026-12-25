import type { Metadata } from "next";
import Link from "next/link";
import { ContentTabs, contentTabs, type ContentTab } from "@/components/admin/content-tabs";
import { FilterBar, stateFilter } from "@/components/admin/filter-bar";
import { PageHeader } from "@/components/admin/page-header";
import { ItemsTable } from "@/components/admin/items-table";
import { SeriesTable } from "@/components/admin/series-table";
import { TaxonomyLists } from "@/components/admin/taxonomy-lists";
import { TrashList } from "@/components/admin/trash-list";
import { UnfoundVideos } from "@/components/admin/unfound-videos";
import { Button } from "@/components/ui/button";
import { adminGet } from "@/lib/api/admin-server";
import type { Item, Series, Term, TrashEntry } from "@/lib/api/content";
import { strings } from "@/lib/strings";

const copy = strings.content;

export const metadata: Metadata = { title: copy.title };

type Query = Record<string, string | string[] | undefined>;
type List<T> = { data: T[] };

/** `/admin/series`: السلاسل والدروس, four tabs over the whole content (`contracts/ui-routes.md`). */
export default async function Page({ searchParams }: { searchParams: Promise<Query> }) {
  const query = await searchParams;
  const one = (name: string) => (typeof query[name] === "string" ? (query[name] as string) : undefined);
  const tab: ContentTab = contentTabs.find((name) => name === one("tab")) ?? "series";
  const action =
    tab === "series"
      ? { href: "/admin/series/new", label: copy.list.add }
      : tab === "items"
        ? { href: "/admin/items/new", label: copy.item.add }
        : null;
  return (
    <>
      <PageHeader
        title={copy.title}
        subtitle={copy.subtitle}
        actions={
          action ? (
            <Button asChild size="sm" className="text-small">
              <Link href={action.href}>{action.label}</Link>
            </Button>
          ) : null
        }
      />
      <ContentTabs active={tab} />
      {tab === "series" || tab === "items" ? <UnfoundVideos /> : null}
      {tab === "series" ? <SeriesTab state={one("state")} category={one("category")} q={one("q")} /> : null}
      {tab === "items" ? (
        <ItemsTab state={one("state")} category={one("category")} type={one("type")} page={one("page")} />
      ) : null}
      {tab === "taxonomy" ? <TaxonomyTab /> : null}
      {tab === "trash" ? <TrashList initial={(await adminGet<List<TrashEntry>>("/trash")).data} /> : null}
    </>
  );
}

function termOptions(terms: Term[]) {
  return terms.map((term) => ({ value: term.id, label: term.name }));
}

async function SeriesTab({ state, category, q }: { state?: string; category?: string; q?: string }) {
  const [series, categories] = await Promise.all([
    adminGet<List<Series>>("/series", { state, category, q }),
    adminGet<List<Term>>("/categories"),
  ]);
  return (
    <>
      <FilterBar
        label={copy.list.filtersAria}
        search={copy.list.search}
        filters={[{ name: "category", label: copy.category, options: termOptions(categories.data) }, stateFilter]}
      />
      <div className="mt-4">
        <SeriesTable series={series.data} filtered={Boolean(state || category || q)} />
      </div>
    </>
  );
}

async function ItemsTab({ state, category, type, page }: { state?: string; category?: string; type?: string; page?: string }) {
  const [items, types, categories] = await Promise.all([
    adminGet<List<Item> & { total: number; page: number; page_size: number }>("/items", {
      kind: "standalone",
      state,
      category,
      type,
      page,
    }),
    adminGet<List<Term>>("/item-types"),
    adminGet<List<Term>>("/categories"),
  ]);
  const pages = Math.max(1, Math.ceil(items.total / items.page_size));
  const pageHref = (target: number) => {
    const search = new URLSearchParams({ tab: "items" });
    for (const [name, value] of Object.entries({ state, category, type })) if (value) search.set(name, value);
    if (target > 1) search.set("page", String(target));
    return `/admin/series?${search}`;
  };
  return (
    <>
      <FilterBar
        label={copy.item.filtersAria}
        filters={[
          { name: "type", label: copy.item.type, options: termOptions(types.data) },
          { name: "category", label: copy.category, options: termOptions(categories.data) },
          stateFilter,
        ]}
      />
      <div className="mt-4">
        <ItemsTable items={items.data} filtered={Boolean(state || category || type)} />
      </div>
      {pages > 1 ? (
        <nav aria-label={copy.item.pages} className="mt-4 flex items-center justify-center gap-3 text-small">
          {items.page > 1 ? (
            <Button asChild variant="secondary" size="sm">
              <Link href={pageHref(items.page - 1)}>{copy.item.previous}</Link>
            </Button>
          ) : null}
          <span>{copy.item.page(items.page, pages)}</span>
          {items.page < pages ? (
            <Button asChild variant="secondary" size="sm">
              <Link href={pageHref(items.page + 1)}>{copy.item.next}</Link>
            </Button>
          ) : null}
        </nav>
      ) : null}
    </>
  );
}

async function TaxonomyTab() {
  const [categories, itemTypes] = await Promise.all([
    adminGet<List<Term>>("/categories"),
    adminGet<List<Term>>("/item-types"),
  ]);
  return <TaxonomyLists categories={categories.data} itemTypes={itemTypes.data} />;
}
