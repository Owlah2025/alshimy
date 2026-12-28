import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { AttemptPage } from "@/components/exams/attempt-page";
import { strings } from "@/lib/strings";

/** Of one person, so for no search engine. */
export const metadata: Metadata = { title: strings.attempt.title, robots: { index: false, follow: false } };

const isID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

/** `/me/attempts/{id}`: a frame. No question and no result is in what the server sends; the browser asks the API for them. */
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!isID.test(id)) notFound();
  return <AttemptPage id={id} />;
}
