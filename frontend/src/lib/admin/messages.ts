import { ProblemError } from "../api/problem";
import { strings } from "../strings";
import { UploadError } from "../upload/upload";

const copy = strings.content;

/** What went wrong, in the admin's words, for any failed admin request or upload. */
export function adminMessage(error: unknown): string {
  if (error instanceof UploadError) return copy.upload.errors[error.code];
  if (!(error instanceof ProblemError)) return copy.errors.connection;
  const { code, status, usage_count: used } = error.problem;
  if (code === "IN_USE") return copy.errors.inUse(used ?? 1);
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
