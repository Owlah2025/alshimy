import type { PublicExam } from "../api/public-types";
import { countOf } from "../formatters/count";
import { strings } from "../strings";

const words = strings.exams;

type Counts = Pick<PublicExam, "questions" | "essays" | "duration_min" | "pass_pct" | "max_attempts">;

/** «7 أسئلة (منها 2 مقالي) · 20 دقيقة · النجاح 60% · 3 محاولات» (SeriesDetail artboard). */
export function examFacts(exam: Counts): string {
  const essays = exam.essays === 0 ? "" : ` (${exam.essays === exam.questions ? words.allEssays : words.someEssays(exam.essays)})`;
  return [
    countOf(exam.questions, "question") + essays,
    countOf(exam.duration_min, "minute"),
    words.passMark(exam.pass_pct),
    countOf(exam.max_attempts, "attempt"),
  ].join(" · ");
}

/** What happens in the exam, before anybody starts it (Exam artboard). It names kinds and numbers, never a question. */
export function examRules(exam: Counts & { series: Pick<PublicExam["series"], "award"> }): string {
  const { rules } = words;
  const choices = exam.questions - exam.essays;
  const kinds = [];
  if (choices > 0) kinds.push(countOf(choices, "choiceQuestion"));
  if (exam.essays > 0) kinds.push(countOf(exam.essays, "essayQuestion"));
  const grading = exam.essays === 0 ? rules.graded : choices === 0 ? rules.byHand : rules.mixed;
  const award = exam.series.award === "none" ? [] : [words.award[exam.series.award]];
  return [rules.has(kinds), grading, rules.clock, ...award].join(" ");
}
