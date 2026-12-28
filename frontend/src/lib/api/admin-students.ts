import { adminRequest } from "./admin";
import type { AttemptRow } from "./admin-attempts";
import { authenticatedRequest } from "./http";
import { sessionCSRFToken } from "./identity";

/** The students in the panel (`contracts/http-api.md` of spec 007, "Admin"). */

export type StudentState = "active" | "suspended";

export type StudentLine = {
  id: string;
  version: number;
  name: string;
  email: string;
  state: StudentState;
  created_at: string;
  attempts: number;
};

export type StudentLines = { data: StudentLine[]; total: number; page: number; page_size: number };

export type StudentAccount = StudentLine & {
  /** The name stands in a request for an ijazah. An admin can still correct it. */
  name_locked: boolean;
  telegram: boolean;
  exams: { series: { id: string | null; title: string }; attempts: AttemptRow[] }[];
};

export type SuspensionReason = "abuse" | "request" | "other";

const one = (id: string) => `/students/${encodeURIComponent(id)}`;

export const studentsApi = {
  /** In a body: a name and an address do not belong into an address of the API (FR-046). */
  search: (q: string, state: StudentState | null, page: number) => adminRequest<StudentLines>("POST", "/students/search", { body: { q, state, page } }),
  rename: (id: string, version: number, name: string) => adminRequest<StudentAccount>("PATCH", one(id), { version, body: { name } }),
  suspend: (id: string, version: number, reason: SuspensionReason) =>
    adminRequest<StudentAccount>("POST", `${one(id)}/suspension`, { version, body: { reason } }),
  reinstate: (id: string, version: number) => adminRequest<StudentAccount>("DELETE", `${one(id)}/suspension`, { version }),
};

/** The password once more: for ten minutes the session may do what cannot be taken back. */
export async function confirmSession(password: string): Promise<void> {
  await authenticatedRequest<null>("/session-confirmations", "POST", await sessionCSRFToken(), { password });
}
