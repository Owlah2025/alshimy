import type { Metadata } from "next";
import Link from "next/link";
import { PageHeader } from "@/components/admin/page-header";
import { QuestionScreen } from "@/components/admin/questions/question-screen";
import type { Question } from "@/lib/api/admin-questions";
import { adminGet } from "@/lib/api/admin-server";
import type { Term } from "@/lib/api/content";
import type { SiteSettings } from "@/lib/api/settings";
import { strings } from "@/lib/strings";

/** The title of the tab says nothing of the question: a browser keeps titles. */
export const metadata: Metadata = { title: strings.inbox.title };

/** `/admin/questions/[id]`: one question and its answer (`specs/006-ask-the-sheikh/contracts/ui-routes.md`). */
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const [question, categories, settings] = await Promise.all([
    adminGet<Question>(`/questions/${encodeURIComponent(id)}`),
    adminGet<{ data: Term[] }>("/categories"),
    adminGet<SiteSettings>("/site-settings"),
  ]);
  return (
    <div className="max-w-[760px]">
      <PageHeader
        crumb={
          <Link href="/admin/questions" className="inline-flex min-h-11 items-center hover:underline">
            {strings.inbox.title}
          </Link>
        }
        title={strings.desk.title(question.code)}
      />
      {/* Keyed: «السؤال اللي بعده» begins anew. */}
      <QuestionScreen
        key={question.id}
        initial={question}
        categories={categories.data.map(({ id: category, name }) => ({ id: category, name }))}
        telegram={settings.answers_by_telegram}
      />
    </div>
  );
}
