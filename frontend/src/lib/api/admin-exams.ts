import { adminRequest } from "./admin";
import type { PublishState, Series } from "./content";

/** `contracts/http-api.md` of spec 007, "Admin". */

type Written = { id: string; text: string };
/** The right answer of a choice is the id of an option; of the other kind "true" or "false". */
type Answered = { right: string | null; explanation: string | null };
export type ExamOption = { id: string; text: string };
export type ExamQuestion =
  | (Written & Answered & { kind: "choice"; options: ExamOption[] })
  | (Written & Answered & { kind: "true_false" })
  | (Written & { kind: "essay"; points: number; max_length: number; notes: string | null });
export type QuestionKind = ExamQuestion["kind"];

export type ExamSettings = {
  /** Null until an admin sets them (BR-E4). */
  duration_min: number | null;
  max_attempts: number | null;
  pass_pct: number;
  shuffle: boolean;
  /** When the right answers appear: after passing or the last attempt, or after each one. */
  reveal: "final" | "each";
};

export type ExamSeries = {
  id: string;
  title: string;
  status: Series["status"];
  state: PublishState;
  award_type: Series["award_type"];
};

export type ExamSummary = {
  id: string;
  version: number;
  published: boolean;
  /** There are changes that the students do not have. */
  draft: boolean;
  questions: number;
  essays: number;
  points: number;
  waiting: number;
  attempts: number;
};

export type Exam = Omit<ExamSummary, "questions"> & {
  series: ExamSeries;
  settings: ExamSettings;
  questions: ExamQuestion[];
  /** Null while nothing was ever published. */
  published_questions: number | null;
  /** How many students are inside now. */
  running: number;
  /** Somebody who can enter again has seen the right answers. */
  any_revealed: boolean;
  changed: "structure" | "wording" | null;
};

export type ExamGap = {
  question: string | null;
  what: "questions" | "duration" | "attempts" | "text" | "options" | "option_text" | "same_options" | "right";
};

export type ExamList = { data: { series: ExamSeries; exam: ExamSummary | null }[]; waiting: number };
/** A series without an exam answers with itself. */
export type ExamOfSeries = Exam | { exam: null; series: ExamSeries };

export const isExam = (answer: ExamOfSeries): answer is Exam => "id" in answer;

const one = (id: string) => `/exams/${encodeURIComponent(id)}`;

export const examsApi = {
  create: (series: string) => adminRequest<Exam>("POST", `/series/${encodeURIComponent(series)}/exam`),
  change: (id: string, version: number, settings: Partial<ExamSettings>) => adminRequest<Exam>("PATCH", one(id), { version, body: settings }),
  saveQuestion: (id: string, version: number, question: ExamQuestion) =>
    adminRequest<Exam>("PUT", `${one(id)}/questions/${question.id}`, { version, body: question }),
  removeQuestion: (id: string, version: number, question: string) => adminRequest<Exam>("DELETE", `${one(id)}/questions/${question}`, { version }),
  order: (id: string, version: number, questions: string[]) => adminRequest<Exam>("PUT", `${one(id)}/order`, { version, body: { questions } }),
  /** `as` is what an admin calls changed words; null where the server has nothing to ask. */
  publish: (id: string, version: number, as: "correction" | "version" | null) =>
    adminRequest<Exam>("POST", `${one(id)}/publication`, { version, body: { as } }),
  close: (id: string, version: number) => adminRequest<Exam>("DELETE", `${one(id)}/publication`, { version }),
  discardDraft: (id: string, version: number) => adminRequest<Exam>("DELETE", `${one(id)}/draft`, { version }),
  remove: (id: string, version: number) => adminRequest<void>("DELETE", one(id), { version }),
};
