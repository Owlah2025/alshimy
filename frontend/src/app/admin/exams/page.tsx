import type { Metadata } from "next";
import Link from "next/link";
import { CreateExam } from "@/components/admin/exams/create-exam";
import { PageHeader } from "@/components/admin/page-header";
import { AdminTable, Cell, RowHead, rowActionClass } from "@/components/admin/table";
import { EmptyState } from "@/components/common/empty-state";
import { Badge } from "@/components/ui/badge";
import type { ExamList, ExamSeries, ExamSummary } from "@/lib/api/admin-exams";
import { adminGet } from "@/lib/api/admin-server";
import { strings } from "@/lib/strings";

const words = strings.examBuilder;

export const metadata: Metadata = { title: words.title };

/** `/admin/exams`: the series with an exam, and below them the finished ones without (D22). */
export default async function Page() {
  const { data } = await adminGet<ExamList>("/exams");
  const built = data.filter((line): line is { series: ExamSeries; exam: ExamSummary } => line.exam !== null);
  const without = data.filter((line) => line.exam === null);
  return (
    <>
      <PageHeader title={words.title} subtitle={words.subtitle} />
      <div className="mt-[22px]">
        {built.length === 0 ? (
          <EmptyState headingLevel={2} title={words.list.empty} description={words.list.emptyBody} />
        ) : (
          <AdminTable
            caption={words.list.caption}
            testID="exams-table"
            columns={[
              { label: words.list.columns.series, className: "w-[44%]" },
              { label: words.list.columns.state, className: "w-[26%]" },
              { label: words.list.columns.questions, className: "w-[12%]" },
              { label: words.list.columns.attempts, className: "w-[18%]" },
            ]}
          >
            {built.map(({ series, exam }) => (
              <tr key={exam.id}>
                <RowHead>
                  <Link href={`/admin/exams/${series.id}`} className={rowActionClass}>
                    {series.title}
                  </Link>
                </RowHead>
                <Cell>
                  <span className={exam.published ? "text-badge-completed-foreground" : undefined}>
                    {strings.content.states[exam.published ? "published" : "draft"]}
                  </span>
                  {exam.published && exam.draft ? <span className="block text-xs text-badge-ongoing-foreground">{words.changedBadge}</span> : null}
                </Cell>
                <Cell>{exam.questions}</Cell>
                <Cell>
                  <span className="flex flex-wrap items-center gap-2">
                    {exam.attempts}
                    {exam.waiting > 0 ? (
                      <Badge size="sm" variant="pending">
                        {words.list.waiting(exam.waiting)}
                      </Badge>
                    ) : null}
                  </span>
                </Cell>
              </tr>
            ))}
          </AdminTable>
        )}
      </div>
      {without.length > 0 ? (
        <section className="mt-8" aria-labelledby="without-exam">
          <h2 id="without-exam" className="font-body text-base font-semibold text-heading">
            {words.list.without}
          </h2>
          <ul className="mt-3 divide-y divide-border rounded-lg border border-border bg-card px-4">
            {without.map(({ series }) => (
              <li key={series.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                <span className="min-w-0 break-words text-small font-medium">{series.title}</span>
                <CreateExam series={series} named />
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </>
  );
}
