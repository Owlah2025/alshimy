import type { Metadata } from "next";
import Link from "next/link";
import { CreateExam } from "@/components/admin/exams/create-exam";
import { ExamBuilder } from "@/components/admin/exams/exam-builder";
import { PageHeader } from "@/components/admin/page-header";
import { EmptyState } from "@/components/common/empty-state";
import { isExam, type ExamOfSeries } from "@/lib/api/admin-exams";
import { adminGet } from "@/lib/api/admin-server";
import { strings } from "@/lib/strings";

const words = strings.examBuilder;

export const metadata: Metadata = { title: words.title };

/** `/admin/exams/[series]`: the builder of a series' exam (AdminExam artboard), or the way to begin one. */
export default async function Page({ params }: { params: Promise<{ series: string }> }) {
  const { series: id } = await params;
  const answer = await adminGet<ExamOfSeries>(`/series/${encodeURIComponent(id)}/exam`);
  if (isExam(answer)) return <ExamBuilder key={answer.id} initial={answer} />;
  const { series } = answer;
  return (
    <>
      <PageHeader
        crumb={
          <>
            <Link href="/admin/exams" className="text-primary hover:underline">
              {words.title}
            </Link>{" "}
            ‹{" "}
            <Link href={`/admin/series/${series.id}`} className="text-primary hover:underline">
              {series.title}
            </Link>
          </>
        }
        title={words.heading(series.title)}
      />
      <div className="mt-[22px]">
        <EmptyState headingLevel={2} title={words.noExam} description={words.noExamBody} action={<CreateExam series={series} />} />
      </div>
    </>
  );
}
