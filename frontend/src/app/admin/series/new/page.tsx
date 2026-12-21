import type { Metadata } from "next";
import Link from "next/link";
import { NewSeries } from "@/components/admin/new-series";
import { PageHeader } from "@/components/admin/page-header";
import { adminGet } from "@/lib/api/admin-server";
import type { Term } from "@/lib/api/content";
import { strings } from "@/lib/strings";

const copy = strings.content.series;

export const metadata: Metadata = { title: copy.newTitle };

/** `/admin/series/new`: the series form (`contracts/ui-routes.md`). */
export default async function Page() {
  const categories = await adminGet<{ data: Term[] }>("/categories");
  return (
    <>
      <PageHeader
        crumb={
          <Link href="/admin/series" className="text-primary hover:underline">
            {copy.crumb}
          </Link>
        }
        title={copy.newTitle}
        subtitle={copy.newSubtitle}
      />
      <NewSeries categories={categories.data} />
    </>
  );
}
