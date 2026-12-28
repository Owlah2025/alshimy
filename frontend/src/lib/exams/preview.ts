import type { ExamQuestion } from "../api/admin-exams";
import type { AskedQuestion } from "../api/attempts";

/** The questions of a draft as a student gets them (FR-021): built field by field, without right answers, explanations and notes. */
export function askedAs(questions: ExamQuestion[], shuffled: boolean): AskedQuestion[] {
  const asked = questions.map((question): AskedQuestion => {
    const { id, text } = question;
    if (question.kind === "essay") return { id, kind: "essay", text, points: question.points, max_length: question.max_length };
    if (question.kind === "choice") return { id, kind: "choice", text, points: 1, options: question.options.map((option) => ({ id: option.id, text: option.text })) };
    return { id, kind: "true_false", text, points: 1 };
  });
  // Their order is made for each student at the start; only that essays come last is the same for all (research R12).
  return shuffled ? [...asked.filter(({ kind }) => kind !== "essay"), ...asked.filter(({ kind }) => kind === "essay")] : asked;
}
