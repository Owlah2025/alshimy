import type { ExamGap } from "./admin-exams";
import type { ManualStream } from "./admin-live";
import type { Finding } from "./admin-questions";

export type ProblemViolation = {
  code: string;
  detail?: string;
  location?: string;
  pointer?: string;
  parameter?: string;
};

export type ApiProblem = {
  type: string;
  title: string;
  status: number;
  detail?: string;
  code: string;
  request_id?: string;
  errors?: ProblemViolation[];
  /** With `IN_USE`: how many records still use the one that was to be deleted. */
  usage_count?: number;
  /** With `PLAYLIST_ALREADY_IMPORTED`: the series that has the playlist. */
  series_id?: string;
  /** With `PLAYLIST_TOO_LONG`: how many videos the playlist has. With `MISSING_CHANGED`: how many lessons would be hidden now. */
  count?: number;
  /** With `LIVE_ALREADY_ON`: the stream that is on. */
  current?: ManualStream;
  /** With `INTAKE_CLOSED`: the admins' own message, which can be empty. */
  message?: string;
  /** With `QUESTION_LIMIT_EMAIL`: how many questions an address can send in a day. */
  limit?: number;
  /** With `EMAIL_DAY_FULL`: from when codes are sent again. */
  resume_at?: string;
  /** With `EXAM_INCOMPLETE`: everything that is missing before publishing. */
  missing?: ExamGap[];
  /** With `STILL_RUNNING`: when the attempt ends at the latest. */
  ends_at?: string;
  /** With `PERSONAL_DETAILS_FOUND`: what may say who asked, and nobody let stand. */
  findings?: Finding[];
};

export class ProblemError extends Error {
  constructor(
    public readonly problem: ApiProblem,
    /** `Retry-After` in seconds, when the server named a time. */
    public readonly retryAfter: number | null = null,
  ) {
    super(problem.detail ?? problem.title);
    this.name = "ProblemError";
  }
}

export function isProblem(value: unknown): value is ApiProblem {
  if (!value || typeof value !== "object") return false;
  const candidate = value as Record<string, unknown>;
  return (
    typeof candidate.type === "string" &&
    typeof candidate.title === "string" &&
    typeof candidate.status === "number" &&
    typeof candidate.code === "string"
  );
}
