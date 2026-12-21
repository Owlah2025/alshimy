import type { Metadata } from "next";
import { SeriesEditor } from "@/components/admin/series-editor";
import { adminGet } from "@/lib/api/admin-server";
import type { Series, Term } from "@/lib/api/content";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.content.title };

/** `/admin/series/[id]`: the series editor (AdminContent artboard). `?lesson=4` opens lesson 4. */
export default async function Page({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ lesson?: string | string[] }>;
}) {
  const [{ id }, { lesson }] = await Promise.all([params, searchParams]);
  const [series, categories] = await Promise.all([
    adminGet<Series>(`/series/${encodeURIComponent(id)}`),
    adminGet<{ data: Term[] }>("/categories"),
  ]);
  return <SeriesEditor initial={series} categories={categories.data} lessonNumber={lesson ? Number(lesson) : null} />;
}
