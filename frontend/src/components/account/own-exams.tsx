import Link from "next/link";
import { ChevronLeft } from "lucide-react";
import type { MyExam } from "@/lib/api/attempts";
import { lineOf } from "@/lib/exams/standing";
import { attemptHref, examHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { RunningTime } from "./running-time";

const { mine: words, standing } = strings.attempt;
const link = "rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

/** «الاختبارات» (D8): each exam that the student entered, how far they are, and the way to every attempt. */
export function OwnExams({ exams }: { exams: MyExam[] }) {
  if (exams.length === 0) {
    return (
      <div className="mt-2.5 rounded-lg border border-border bg-card px-3.5 pb-1 pt-3">
        <p className="text-[15px] leading-[1.7] text-muted-foreground">{words.empty}</p>
        <Link href="/exams" className={cn(link, "inline-flex min-h-11 items-center text-sm font-medium text-primary underline-offset-4 hover:underline")}>
          {words.find}
        </Link>
      </div>
    );
  }
  return (
    <ul className="mt-2.5 flex flex-col gap-2.5" data-testid="own-exams">
      {exams.map(({ series, best, attempts, attempts_used, attempts_left }) => (
        <li key={attempts[0]?.id ?? series.title} className="rounded-lg border border-border bg-card">
          <div className="px-3.5 pb-1.5 pt-3">
            <h3 className="font-body text-[15px] font-semibold text-foreground">
              {series.slug === null ? (
                series.title
              ) : (
                <Link href={examHref(series.slug)} className={cn(link, "break-words text-foreground underline-offset-4 hover:underline")}>
                  {series.title}
                </Link>
              )}
            </h3>
            <p className="text-[13px] leading-[1.7] text-muted-foreground">
              {[best ? `${standing.best(best.percent)}${best.passed ? ` · ${words.passedWord}` : ""}` : null, words.used(attempts_used, attempts_used + attempts_left)]
                .filter(Boolean)
                .join(" · ")}
            </p>
          </div>
          <ul>
            {attempts.map((attempt) => (
              <li key={attempt.id}>
                <Link
                  href={attemptHref(attempt.id)}
                  className="flex min-h-11 items-center gap-2 border-t border-table-line px-3.5 py-2 text-sm text-foreground hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                >
                  <span className="text-muted-foreground">{words.number(attempt.number)}</span>
                  <span
                    className={cn(
                      "flex min-w-0 flex-1 flex-wrap items-center gap-x-2 font-medium",
                      attempt.passed === true && "text-badge-completed-foreground",
                      attempt.state === "waiting" && "text-badge-ongoing-foreground",
                    )}
                  >
                    {attempt.state === "running" ? <span aria-hidden className="size-2 shrink-0 rounded-full bg-destructive" /> : null}
                    {lineOf(attempt)}
                    {attempt.remaining_ms !== null ? <RunningTime remaining={attempt.remaining_ms} /> : null}
                  </span>
                  <ChevronLeft className="size-4 shrink-0 text-chevron" strokeWidth={2} aria-hidden />
                </Link>
              </li>
            ))}
          </ul>
        </li>
      ))}
    </ul>
  );
}
