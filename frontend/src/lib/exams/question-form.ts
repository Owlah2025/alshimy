import type { ExamOption, ExamQuestion, QuestionKind } from "../api/admin-exams";
import { westernDigits } from "../upload/match";

/** How many options a choice has (BR-E5). */
export const LEAST_OPTIONS = 2;
export const MOST_OPTIONS = 6;
export const MOST_QUESTIONS = 100;
/** As many empty options as the AdminExam artboard has. */
const DRAWN_OPTIONS = 4;

const DEFAULT_POINTS = 5;
const DEFAULT_LENGTH = 1500;

/** A question while it is written: what each kind has is kept, so another kind can be looked at without losing it. */
export type QuestionForm = {
  id: string;
  kind: QuestionKind;
  text: string;
  options: ExamOption[];
  rightOption: string | null;
  rightWord: string | null;
  explanation: string;
  points: string;
  maxLength: string;
  notes: string;
};

/** Not on the server until it is saved. */
export function newQuestion(newID: () => string): ExamQuestion {
  return { id: newID(), kind: "choice", text: "", options: [], right: null, explanation: null };
}

export function formOf(question: ExamQuestion, newID: () => string): QuestionForm {
  const options = question.kind === "choice" ? question.options : [];
  const right = question.kind === "essay" ? null : question.right;
  return {
    id: question.id,
    kind: question.kind,
    text: question.text,
    options: options.length > 0 ? options : Array.from({ length: DRAWN_OPTIONS }, () => ({ id: newID(), text: "" })),
    rightOption: question.kind === "choice" ? right : null,
    rightWord: question.kind === "true_false" ? right : null,
    explanation: question.kind === "essay" ? "" : (question.explanation ?? ""),
    points: String(question.kind === "essay" ? question.points : DEFAULT_POINTS),
    maxLength: String(question.kind === "essay" ? question.max_length : DEFAULT_LENGTH),
    notes: question.kind === "essay" ? (question.notes ?? "") : "",
  };
}

const number = (text: string) => (text.trim() === "" ? Number.NaN : Number(westernDigits(text.trim())));
const written = (text: string) => text.trim() || null;

/** What is sent. An option that was left empty holds nothing, so it goes, as long as two are there. */
export function questionOf(form: QuestionForm): ExamQuestion {
  const { id, text } = form;
  switch (form.kind) {
    case "essay":
      return { id, kind: "essay", text, points: number(form.points), max_length: number(form.maxLength), notes: written(form.notes) };
    case "true_false":
      return { id, kind: "true_false", text, right: form.rightWord, explanation: written(form.explanation) };
    case "choice": {
      const options = form.options.filter((option, i) => i < LEAST_OPTIONS || option.text.trim() !== "" || option.id === form.rightOption);
      return { id, kind: "choice", text, options, right: form.rightOption, explanation: written(form.explanation) };
    }
  }
}

/** Whether something would be lost. Compared as it would be sent, so an empty option too many is no change. */
export function isChanged(form: QuestionForm, saved: ExamQuestion, newID: () => string): boolean {
  const before = formOf(saved, newID);
  // The empty options of a new question have new ids each time.
  if (saved.kind === "choice" && saved.options.length === 0) before.options = form.options.map(({ id }) => ({ id, text: "" }));
  return JSON.stringify(questionOf(form)) !== JSON.stringify(questionOf(before));
}

/** The questions with one of them a place up or down, or null at the end of the list. */
export function moved(ids: string[], id: string, by: -1 | 1): string[] | null {
  const from = ids.indexOf(id);
  const to = from + by;
  if (from < 0 || to < 0 || to >= ids.length) return null;
  const next = [...ids];
  [next[from], next[to]] = [next[to], next[from]];
  return next;
}

/** The smallest number of points that passes, as the server counts it (research R12). */
export function pointsToPass(passPct: number, total: number): number {
  return Math.ceil((passPct * total) / 100);
}
