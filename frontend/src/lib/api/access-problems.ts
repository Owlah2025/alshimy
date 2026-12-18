import { ProblemError } from "./problem";

/**
 * The server's refusal to confirm a payment for a Course that has no default access expiry yet.
 *
 * The request itself is still eligible; the Admin has to set the Course's access period first. The
 * server's own sentence is English-only, so the interface recognises the refusal by its type and
 * says it in the reader's language, with the step that fixes it.
 */
export const EXPIRY_REQUIRED_PROBLEM = "course-default-access-expiry-required";

export function isExpiryRequired(cause: unknown): boolean {
  if (!(cause instanceof ProblemError)) return false;
  const type = cause.problem.type;
  return type === EXPIRY_REQUIRED_PROBLEM || type.endsWith(`/${EXPIRY_REQUIRED_PROBLEM}`);
}
