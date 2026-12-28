import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { AttemptList } from "@/components/admin/exams/attempt-list";
import { CreateExam } from "@/components/admin/exams/create-exam";
import { ExamBuilder } from "@/components/admin/exams/exam-builder";
import { ExamCrumb } from "@/components/admin/exams/exam-crumb";
import { PageHeader } from "@/components/admin/page-header";
import { EmptyState } from "@/components/common/empty-state";
import type { AttemptList as List } from "@/lib/api/admin-attempts";
import { isExam, type Exam, type ExamOfSeries } from "@/lib/api/admin-exams";
import { adminGet } from "@/lib/api/admin-server";
import { attemptsHref, attemptView } from "@/lib/exams/attempt-list";
import { strings } from "@/lib/strings";

const words = strings.examBuilder;

export const metadata: Metadata = { title: words.title };

type Query = Record<string, string | string[] | undefined>;

/** `/admin/exams/[series]`: the builder of a series' exam (AdminExam artboard), its attempts, or the way to begin one. */
export default async function Page({ params, searchParams }: { params: Promise<{ series: string }>; searchParams: Promise<Query> }) {
  const [{ series: id }, query] = await Promise.all([params, searchParams]);
  const answer = await adminGet<ExamOfSeries>(`/series/${encodeURIComponent(id)}/exam`);
  if (isExam(answer)) return query.tab === "attempts" ? <Attempts exam={answer} query={query} /> : <ExamBuilder key={answer.id} initial={answer} />;
  const { series } = answer;
  return (
    <>
      <PageHeader crumb={<ExamCrumb series={series} />} title={words.heading(series.title)} />
      <div className="mt-[22px]">
        <EmptyState headingLevel={2} title={words.noExam} description={words.noExamBody} action={<CreateExam series={series} />} />
      </div>
    </>
  );
}

async function Attempts({ exam, query }: { exam: Exam; query: Query }) {
  const view = attemptView(query);
  const list = await adminGet<List>(`/exams/${exam.id}/attempts`, { state: view.state === "all" ? undefined : view.state, page: String(view.page) });
  // The last page is gone once its attempts are deleted.
  const pages = Math.max(1, Math.ceil(list.total / list.page_size));
  if (view.page > pages) redirect(attemptsHref(exam.series.id, { state: view.state, page: pages }));
  return <AttemptList exam={exam} list={list} view={view} />;
}
