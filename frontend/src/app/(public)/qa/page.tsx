import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { QuestionsView } from "@/components/questions/questions-view";
import { readQuestions } from "@/lib/api/public";
import { pageParam, textParam, type QueryValue } from "@/lib/api/public-params";
import { todayInCairo } from "@/lib/formatters/relative-day";
import { listPath, pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

type Props = { searchParams: Promise<Record<string, QueryValue>> };

export async function generateMetadata({ searchParams }: Props): Promise<Metadata> {
  const { category, page } = await searchParams;
  return pageMetadata(await getSite(), { title: strings.layout.items.qa, path: listPath("/qa", page, category) });
}

/** `/qa` (QA artboard; spec 006, FR-035): the answers that were published, without anything of who asked. */
export default async function QuestionsPage({ searchParams }: Props) {
  const query = await searchParams;
  const category = textParam(query.category);
  const list = await readQuestions({ category, page: pageParam(query.page) ?? notFound() });
  return <QuestionsView list={list} category={category} today={todayInCairo()} />;
}
