import Link from "next/link";
import { Award } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { PublicExam } from "@/lib/api/public-types";
import { examFacts } from "@/lib/exams/about";
import { examHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.exams;

/**
 * The exam of a series (SeriesDetail artboard): on the page of the series and of its lessons, and in the list of the open ones,
 * where it has the name of its series (D11). While the series goes on it has no button.
 */
export function ExamCard({ exam, named = false, className }: { exam: PublicExam; named?: boolean; className?: string }) {
  const { series } = exam;
  return (
    <section aria-label={words.heading(series.title)} data-testid="exam-card" className={cn("rounded-lg border border-sh-gold-500 bg-card p-3.5 lg:p-4", className)}>
      <div className="flex items-center gap-2.5">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-md bg-badge-ongoing text-badge-ongoing-foreground">
          <Award className="size-5" strokeWidth={1.75} aria-hidden />
        </span>
        <div className="min-w-0">
          <h2 className="font-body text-base font-semibold text-heading">{named ? series.title : exam.open ? words.available : words.ofSeries}</h2>
          <p className="text-caption leading-[1.6] text-muted-foreground">{examFacts(exam)}</p>
        </div>
      </div>
      <p className={cn("mt-2.5 text-sm leading-[1.7] text-sh-ink-600 dark:text-muted-foreground", exam.open && "mb-3")}>
        {exam.open ? `${words.optional} ${words.award[series.award]}` : words.waits}
      </p>
      {exam.open ? (
        <Button asChild size="sm" className="w-full text-[15px]">
          <Link href={examHref(series.slug)} aria-label={named ? words.enterAria(series.title) : undefined}>
            {words.enter}
          </Link>
        </Button>
      ) : null}
    </section>
  );
}
