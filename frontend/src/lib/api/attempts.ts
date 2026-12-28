import { getSession, sessionCSRFToken } from "./identity";
import { authenticatedRequest } from "./http";
import { ProblemError } from "./problem";
import { setSession } from "../identity/session";

/** `contracts/http-api.md` of spec 007, "The student". */

/** `slug` is null while the series is not public. */
export type ExamSeriesName = { title: string; slug: string | null };
export type Choice = { id: string; text: string };

export type AskedQuestion = { id: string; text: string; points: number } & (
  | { kind: "choice"; options: Choice[] }
  | { kind: "true_false" }
  | { kind: "essay"; max_length: number }
);

export type Paper = {
  holder: string;
  /** Nobody held the attempt since this page was loaded the last time. */
  continues: boolean;
  seq: number;
  remaining_ms: number;
  duration_min: number;
  series: ExamSeriesName;
  questions: AskedQuestion[];
  /** By the id of the question: the id of an option, "true", "false" or a text. */
  answers: Record<string, string>;
};

export type SheetAnswer = { question: string } & ({ choice: string | null } | { essay: string | null });
export type Sheet = { holder: string; seq: number; answers: SheetAnswer[] };
export type Stored = { seq: number; remaining_ms: number };

export type Standing = {
  state: "open" | "running" | "waiting" | "passed" | "no_attempts" | "closed";
  attempts_used: number;
  attempts_left: number;
  best: { id: string; points: number; total: number; percent: number; passed: boolean } | null;
  running: string | null;
};

export type AttemptLine = {
  id: string;
  number: number;
  state: "running" | "waiting" | "graded";
  remaining_ms: number | null;
  submitted_at: string | null;
  percent: number | null;
  passed: boolean | null;
  reopened: boolean;
};

/** An exam with everything of this student in it. */
export type MyExam = Standing & { series: ExamSeriesName; attempts: AttemptLine[] };

type OneAttempt = { id: string; series: ExamSeriesName; number: number; attempts: number };
type Submitted = OneAttempt & { submitted_at: string; submitted_by: "student" | "deadline" };
type Score = { points: number; of: number };

export type RunningAttempt = OneAttempt & { state: "running"; remaining_ms: number };
export type WaitingAttempt = Submitted & { state: "waiting"; reopened: boolean; auto: Score; essays_of: number };
export type ReviewedQuestion = {
  text: string;
  mine: string | null;
  explanation: string | null;
  points: number;
  of: number;
  comment: string | null;
} & ({ kind: "choice"; options: Choice[]; right: string } | { kind: "true_false"; right: string } | { kind: "essay" });
export type GradedAttempt = Submitted & {
  state: "graded";
  standing: Standing;
  points: number;
  total: number;
  percent: number;
  passed: boolean;
  auto: Score;
  essays: Score | null;
  essay_marks: (Score & { comment: string | null })[];
  /** Null until the right answers may be seen; `review_after` says what they wait for. */
  review: ReviewedQuestion[] | null;
  review_after: "pass_or_last" | "running" | null;
};
export type Attempt = RunningAttempt | WaitingAttempt | GradedAttempt;

/** How long the page waits for one answer (contracts/attempts.md, "Numbers"). */
const LONGEST = 10_000;

const one = (id: string) => `/me/attempts/${encodeURIComponent(id)}`;

const read = <T>(path: string) => authenticatedRequest<T>(path, "GET", undefined, undefined, AbortSignal.timeout(LONGEST)) as Promise<T>;

async function change<T>(method: "POST" | "PUT", path: string, body: unknown, away = false): Promise<T> {
  const send = async () => (await authenticatedRequest<T>(path, method, await sessionCSRFToken(), body, AbortSignal.timeout(LONGEST), undefined, away)) as T;
  try {
    return await send();
  } catch (error) {
    if (!(error instanceof ProblemError && error.problem.status === 403)) throw error;
    // The form token changed, for one by a new password in another tab.
    setSession(await getSession());
    return send();
  }
}

export const attemptsApi = {
  mine: async () => (await read<{ data: MyExam[] }>("/me/exams")).data,
  mineAt: (slug: string) => read<MyExam>(`/me/exams/${encodeURIComponent(slug)}`),
  start: (slug: string) => change<{ id: string }>("POST", "/me/attempts", { series: slug }),
  read: (id: string) => read<Attempt>(one(id)),
  open: (id: string, page: { after: string | null; as: string | null }) => change<Paper>("POST", `${one(id)}/holder`, page),
  /** `away`: the page is leaving, and the request outlives it. */
  store: (id: string, sheet: Sheet, away = false) => change<Stored>("PUT", `${one(id)}/answers`, sheet, away),
  submit: (id: string, sheet: Sheet) => change<Attempt>("POST", `${one(id)}/submission`, sheet),
};
