import type { Metadata } from "next";
import Link from "next/link";
import { BulkAudio } from "@/components/admin/bulk-audio";
import { PageHeader } from "@/components/admin/page-header";
import { adminGet } from "@/lib/api/admin-server";
import type { Series } from "@/lib/api/content";
import { strings } from "@/lib/strings";

const copy = strings.content.bulk;

export const metadata: Metadata = { title: copy.title };

/** `/admin/series/[id]/bulk-audio`: many recordings at once (`contracts/ui-routes.md`). */
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const series = await adminGet<Series>(`/series/${encodeURIComponent(id)}`);
  return (
    <>
      <PageHeader
        crumb={
          <Link href={`/admin/series/${series.id}`} className="text-primary hover:underline">
            {series.title}
          </Link>
        }
        title={copy.title}
        subtitle={copy.subtitle}
      />
      <BulkAudio series={series} />
    </>
  );
}
