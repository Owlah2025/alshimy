import { adminRequest } from "./admin";
import type { ExamQuestion } from "./admin-exams";

/** Attempts in the panel (`contracts/http-api.md` of spec 007, "Admin"). */

export type AttemptRow = {
  id: string;
  version: number;
  /** A name and no email (Q8). */
  student: { id: string; name: string };
  /** `id` is null when the series is gone. */
  series: { id: string | null; title: string };
  number: number;
  attempts: number;
  state: "running" | "waiting" | "graded";
  started_at: string;
  submitted_at: string | null;
  submitted_by: "student" | "deadline" | null;
  /** What the server counted. */
  auto: { points: number; of: number } | null;
  /** The three are of a released result. */
  points: number | null;
  percent: number | null;
  passed: boolean | null;
  total: number;
  graded_by: string | null;
  reopened: boolean;
  /** The admin who reads was the student. */
  own: boolean;
  /** What became of the message about the last release, if there is one. */
  notice: string | null;
};

/** A question as the admins have it, what the student answered, and what an admin gave for an essay. */
export type MarkedQuestion = { question: ExamQuestion; mine: string | null; points: number | null; comment: string | null };
export type WholeAttempt = AttemptRow & { questions: MarkedQuestion[]; pass_pct: number; graded_at: string | null };

export type AttemptRows = { data: AttemptRow[]; total: number; page: number; page_size: number };

const one = (id: string) => `/attempts/${encodeURIComponent(id)}`;

export const gradingApi = {
  /** What waits in all exams, the oldest first. */
  waiting: (page: number) => adminRequest<AttemptRows>("GET", `/grading?page=${page}`),
  read: (id: string) => adminRequest<WholeAttempt>("GET", one(id)),
  /** `away`: the page may be gone before the answer comes. */
  score: (id: string, version: number, question: string, points: number | null, comment: string | null, away = false) =>
    adminRequest<WholeAttempt>("PUT", `${one(id)}/scores`, { version, body: { question, points, comment }, keepalive: away }),
  /** `total` is what the page announced: that is released, or nothing. */
  release: (id: string, version: number, total: number) => adminRequest<WholeAttempt>("POST", `${one(id)}/release`, { version, body: { total } }),
  reopen: (id: string, version: number) => adminRequest<WholeAttempt>("POST", `${one(id)}/reopening`, { version }),
};
