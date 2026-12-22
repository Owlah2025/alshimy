import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { adminGet } from "@/lib/api/admin-server";
import type { Item, Term } from "@/lib/api/content";
import { strings } from "@/lib/strings";
import { contentTabHref } from "./content-tabs";
import { ItemEditor } from "./item-editor";
import { PageHeader } from "./page-header";

/** The page of one standalone item, new or saved. A lesson's address leads to its series. */
export async function ItemPage({ id }: { id: string | null }) {
  const copy = strings.content.item;
  const [item, types, categories] = await Promise.all([
    id ? adminGet<Item>(`/items/${encodeURIComponent(id)}`) : null,
    adminGet<{ data: Term[] }>("/item-types"),
    adminGet<{ data: Term[] }>("/categories"),
  ]);
  if (id && !item) notFound();
  if (item?.series_id) redirect(`/admin/series/${item.series_id}?lesson=${item.number}`);
  return (
    <>
      <PageHeader
        crumb={
          <Link href={contentTabHref("items")} className="text-primary hover:underline">
            {strings.content.tabs.items}
          </Link>
        }
        title={item ? item.title : copy.newTitle}
        subtitle={item ? undefined : copy.newSubtitle}
      />
      <ItemEditor initial={item} types={types.data} categories={categories.data} />
    </>
  );
}
