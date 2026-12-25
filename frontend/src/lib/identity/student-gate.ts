/**
 * What becomes of a page of the student's own account after one status of the API, kept apart from the server-only module that
 * asks (`require-student.ts`), so it can be tested on its own.
 */
export type StudentGateOutcome =
  | { kind: "allow" }
  | { kind: "sign-in" }
  | { kind: "admin" }
  | { kind: "password-change" }
  | { kind: "fault"; status: number };

/** What `GET /session` says about a reader whom the API refused, or null when there is no session. */
export type RefusedReader = { role?: unknown; password_change_required?: unknown } | null;

export function outcomeOfStudentRead(status: number, reader: RefusedReader): StudentGateOutcome {
  if (status === 200) return { kind: "allow" };
  if (status === 401) return { kind: "sign-in" };
  if (status !== 403) return { kind: "fault", status };
  if (!reader) return { kind: "sign-in" };
  if (reader.password_change_required === true) return { kind: "password-change" };
  if (reader.role === "ADMIN") return { kind: "admin" };
  return { kind: "fault", status };
}
