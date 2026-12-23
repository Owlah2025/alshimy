import { ProblemError } from "../api/problem";
import { clockInCairo } from "../formatters/relative-day";
import { strings } from "../strings";
import { UploadError } from "../upload/upload";

const copy = strings.content;

/** What went wrong, in the admin's words, for any failed admin request or upload. */
export function adminMessage(error: unknown, now: Date = new Date()): string {
  if (error instanceof UploadError) return copy.upload.errors[error.code];
  if (!(error instanceof ProblemError)) return copy.errors.connection;
  const { code, status, usage_count: used, count } = error.problem;
  if (code === "IN_USE") return copy.errors.inUse(used ?? 1);
  if (code === "PLAYLIST_TOO_LONG") return copy.errors.playlistTooLong(count ?? 1001);
  if (code === "MISSING_CHANGED") return copy.errors.missingChanged(count ?? 0);
  if (code === "YOUTUBE_LIMIT_REACHED") {
    return copy.errors.youTubeLimit(clockInCairo(new Date(now.getTime() + (error.retryAfter ?? 0) * 1000)));
  }
  if (Object.hasOwn(copy.errors, code)) return copy.errors[code as "EDIT_CONFLICT"];
  if (status === 401) return copy.errors.signedOut;
  if (status === 403) return copy.errors.forbidden;
  if (status === 422) return copy.errors.invalid;
  return copy.errors.connection;
}

/** Whether the record changed under the admin, so the page has to be loaded again. */
export function isEditConflict(error: unknown): boolean {
  return error instanceof ProblemError && error.problem.code === "EDIT_CONFLICT";
}

/** The series that already has what was to be imported or restored, or undefined. */
export function seriesInTheWay(error: unknown): string | undefined {
  return error instanceof ProblemError ? error.problem.series_id : undefined;
}

/** The refused fields by name, each with its message. */
export function fieldMessages(error: unknown): Record<string, string> {
  if (!(error instanceof ProblemError)) return {};
  const messages: Record<string, string> = {};
  for (const violation of error.problem.errors ?? []) {
    const field = violation.pointer?.replace(/^#?\//, "");
    if (!field) continue;
    messages[field] = Object.hasOwn(copy.fields, violation.code)
      ? copy.fields[violation.code as "REQUIRED"]
      : copy.fields.INVALID_VALUE;
  }
  return messages;
}

/** The code the server gave for one field, or undefined. */
export function fieldCode(error: unknown, field: string): string | undefined {
  if (!(error instanceof ProblemError)) return undefined;
  return error.problem.errors?.find((violation) => violation.pointer?.endsWith(`/${field}`))?.code;
}
