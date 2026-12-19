/**
 * The admin gate's decision for one status of `GET /api/v1/admin/ping`, kept apart from the
 * server-only module that asks, so it can be tested on its own.
 */
/** What the gate decided for one status of `GET /api/v1/admin/ping`. */
export type AdminGateOutcome =
  | { kind: "allow" }
  | { kind: "sign-in" }
  | { kind: "forbidden" }
  | { kind: "fault"; status: number };

/** 204 lets the page render; 401 asks to sign in; 403 is not allowed; anything else is a fault. */
export function outcomeOfPing(status: number): AdminGateOutcome {
  if (status === 204) return { kind: "allow" };
  if (status === 401) return { kind: "sign-in" };
  if (status === 403) return { kind: "forbidden" };
  return { kind: "fault", status };
}
