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

/**
 * The visitor's address, as the web server in front wrote it: one value, or nothing. A list means
 * that somebody else added to it, so none of it is passed on. The API counts reads of a session by
 * address, and without this every admin would share the web container's budget (spec 009, R6).
 */
export function visitorAddress(forwardedFor: string | null): string | null {
  const address = forwardedFor?.trim() ?? "";
  return /^[0-9a-fA-F.:]+$/.test(address) ? address : null;
}

/** The session cookie the API sets (`auth.SessionCookieName` in the backend). */
export const sessionCookieName = "__Host-alshimy_session";

/**
 * Whether the visitor carries a session at all. Without the session cookie the API can only answer
 * 401, so the gate sends the visitor to sign in without asking. This is a refusal only: anything
 * that carries a session is still decided by the API. It also keeps signed-out visitors, who all
 * share one rate budget on the API, from spending it and getting an error in place of sign-in.
 */
export function carriesSession(cookieNames: readonly string[]): boolean {
  return cookieNames.includes(sessionCookieName);
}
