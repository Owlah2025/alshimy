import Link from "next/link";
import { Download } from "lucide-react";
import { EmptyState } from "@/components/common/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { resultsFile, type AttemptList as List } from "@/lib/api/admin-attempts";
import type { Exam } from "@/lib/api/admin-exams";
import { attemptFilters, attemptsHref, messageOf, resultOf, stateTag, type AttemptView } from "@/lib/exams/attempt-list";
import { formatMoment } from "@/lib/formatters/date";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { PageHeader } from "../page-header";
import { Pager } from "../pager";
import { AdminTable, Cell, RowHead, rowActionClass } from "../table";
import { ExamCrumb } from "./exam-crumb";
import { ExamTabs } from "./exam-tabs";

const words = strings.attemptList;
const { columns } = words;

/** «المحاولات» of an exam (D23; FR-042): who took it, with the way to each attempt and the file for a spreadsheet. */
export function AttemptList({ exam, list, view }: { exam: Exam; list: List; view: AttemptView }) {
  const { series } = exam;
  const submitted = list.counts.all - list.counts.running;
  return (
    <>
      <PageHeader
        crumb={<ExamCrumb series={series}>{words.tabs.attempts}</ExamCrumb>}
        title={strings.examBuilder.heading(series.title)}
        actions={
          submitted > 0 ? (
            <Button asChild variant="secondary" size="sm" className="border-input bg-card px-4 text-small font-medium text-primary dark:text-foreground">
              <a href={resultsFile(exam.id)} download aria-describedby="file-hint">
                <Download className="size-4" aria-hidden />
                {words.file}
              </a>
            </Button>
          ) : null
        }
      />
      <ExamTabs series={series.id} attempts={list.counts.all} active="attempts" />
      {submitted > 0 ? (
        <p id="file-hint" className="mt-3 text-[13px] text-muted-foreground">
          {words.fileHint}
        </p>
      ) : null}
      {list.counts.all === 0 ? (
        <div className="mt-5">
          <EmptyState headingLevel={2} title={words.empty} description={words.emptyBody} />
        </div>
      ) : (
        <>
          <nav aria-label={words.filterAria} className="mt-3 flex flex-wrap gap-2">
            {attemptFilters.map((state) => (
              <Link
                key={state}
                href={attemptsHref(series.id, { state })}
                aria-current={state === view.state ? "true" : undefined}
                className={cn(
                  "inline-flex min-h-11 items-center gap-1.5 rounded-pill border px-3.5 text-small font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  state === view.state ? "border-primary bg-primary text-primary-foreground" : "border-border bg-card text-foreground hover:bg-accent",
                )}
              >
                {words.filters[state]} <span className="text-xs">{list.counts[state]}</span>
              </Link>
            ))}
          </nav>
          <div className="mt-3.5">
            {list.data.length === 0 ? (
              <EmptyState density="compact" headingLevel={2} title={words.emptyFilter} />
            ) : (
              <AdminTable
                caption={words.caption}
                minWidth="min-w-[720px]"
                testID="attempts"
                columns={[
                  { label: columns.student, className: "w-[30%]" },
                  { label: columns.number, className: "w-[12%]" },
                  { label: columns.at, className: "w-[22%]" },
                  { label: columns.state, className: "w-[21%]" },
                  { label: columns.message, className: "w-[15%]" },
                ]}
              >
                {list.data.map((attempt) => {
                  const tag = stateTag(attempt);
                  const result = resultOf(attempt);
                  return (
                    <tr key={attempt.id}>
                      <RowHead>
                        <Link href={`/admin/grading/${attempt.id}`} className={rowActionClass}>
                          {attempt.student.name}
                        </Link>
                      </RowHead>
                      <Cell>{words.number(attempt.number, attempt.attempts)}</Cell>
                      <Cell>{formatMoment(attempt.started_at)}</Cell>
                      <Cell>
                        <Badge size="sm" variant={tag.tone}>
                          {tag.text}
                        </Badge>
                        {result ? <span className="mt-1 block">{result}</span> : null}
                      </Cell>
                      <Cell>{messageOf(attempt.notice)}</Cell>
                    </tr>
                  );
                })}
              </AdminTable>
            )}
          </div>
          <Pager
            page={list.page}
            pages={Math.ceil(list.total / list.page_size)}
            label={words.pages}
            hrefOf={(page) => attemptsHref(series.id, { state: view.state, page })}
          />
        </>
      )}
    </>
  );
}
