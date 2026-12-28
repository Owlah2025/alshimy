"use client";

import Link from "next/link";
import { Button } from "@/components/ui/button";
import type { PublicExam } from "@/lib/api/public-types";
import { examOf, standingLine } from "@/lib/exams/standing";
import { attemptHref, examHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { useMyExams } from "./use-my-exams";

const words = strings.exams;

/** The way from a card into its exam, and for a student how far they are with it. The page that the server sends is everybody's. */
export function ExamWay({ exam, named }: { exam: PublicExam; named: boolean }) {
  const mine = examOf(useMyExams() ?? [], exam.series.slug);
  const line = mine ? standingLine(mine) : null;
  const running = mine?.running ?? null;
  return (
    <>
      {line ? (
        <p className="mt-2.5 text-sm font-semibold text-heading" data-testid="exam-standing">
          {line}
        </p>
      ) : null}
      {exam.open || running !== null ? (
        <Button asChild size="sm" className="mt-3 w-full text-[15px]">
          <Link href={running === null ? examHref(exam.series.slug) : attemptHref(running)} aria-label={named ? words.enterAria(exam.series.title) : undefined}>
            {running === null ? words.enter : strings.attempt.start.goOn}
          </Link>
        </Button>
      ) : null}
    </>
  );
}
