import type { AttemptLine, MyExam } from "../api/attempts";
import { strings } from "../strings";

const { standing: words, start, mine } = strings.attempt;

/** Where a student is with an exam, in one line on its card, or null when the card says it already. */
export function standingLine(exam: MyExam): string | null {
  switch (exam.state) {
    case "open":
      return exam.attempts_used > 0 ? start.left(exam.attempts_left) : null;
    case "waiting":
      return exam.attempts.some(({ state, reopened }) => state === "waiting" && reopened) ? words.reopened : words.waiting;
    case "passed":
      return exam.best ? words.passed(exam.best.percent) : null;
    case "no_attempts":
      return exam.best ? `${words.spent} · ${words.best(exam.best.percent)}` : words.spent;
    case "running":
    case "closed":
      return null;
  }
}

/** How one attempt stands, in the list of «حسابي» (D8). */
export function lineOf({ state, percent, passed, reopened }: AttemptLine): string {
  if (state === "running") return start.goOn;
  if (state === "waiting") return reopened ? words.reopened : words.waiting;
  return passed ? mine.passed(percent ?? 0) : mine.failed(percent ?? 0);
}

export function examOf(exams: MyExam[], slug: string): MyExam | null {
  return exams.find(({ series }) => series.slug === slug) ?? null;
}
