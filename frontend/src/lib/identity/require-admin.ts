import "server-only";

import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import { passwordChangePath, withReturnTo } from "./return-to";
import { signInPath } from "./surface-access";

/** The request header `src/middleware.ts` sets to the path being rendered. */
export const pathnameHeader = "x-alshimy-pathname";

/** Where the not-allowed page lives (inside the public layout). */
export const notAllowedPath = "/not-allowed";

/** The API as the Next server reaches it: the compose service, or the local API in development. */
function apiOrigin(): string {
  return (process.env.ALSHIMY_API_ORIGIN ?? "http://127.0.0.1:8080").replace(/\/$/, "");
}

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

async function apiRequest(path: string, cookieHeader: string): Promise<Response> {
  return fetch(`${apiOrigin()}/api/v1${path}`, {
    method: "GET",
    cache: "no-store",
    redirect: "manual",
    headers: {
      Accept: "application/json, application/problem+json",
      "Accept-Language": "ar",
      ...(cookieHeader ? { Cookie: cookieHeader } : {}),
    },
  });
}

/**
 * Whether a refused principal still owes a password change. A restricted admin is refused admin
 * work until the change, and belongs on the change screen rather than on the not-allowed page.
 */
async function owesPasswordChange(cookieHeader: string): Promise<boolean> {
  try {
    const response = await apiRequest("/session", cookieHeader);
    if (!response.ok) return false;
    const body = (await response.json()) as { password_change_required?: unknown };
    return body.password_change_required === true;
  } catch {
    return false;
  }
}

/**
 * The admin gate (`contracts/ui-routes.md`). Asks the API with the visitor's own cookies whether
 * they may do admin work, and renders nothing of the admin area until the answer is 204:
 *
 * - 401: to sign-in, carrying the page they asked for;
 * - 403: to the password-change screen when the credential is restricted, else to the not-allowed
 *   page;
 * - anything else, or no answer: an error, so the area fails closed.
 *
 * The API stays the authorization boundary; this only decides what the browser is shown.
 */
export async function requireAdmin(): Promise<void> {
  const requested = (await headers()).get(pathnameHeader) ?? "/admin";
  const cookieHeader = (await cookies())
    .getAll()
    .map((cookie) => `${cookie.name}=${cookie.value}`)
    .join("; ");

  let status: number;
  try {
    status = (await apiRequest("/admin/ping", cookieHeader)).status;
  } catch {
    throw new Error("The admin check could not reach the API.");
  }

  const outcome = outcomeOfPing(status);
  switch (outcome.kind) {
    case "allow":
      return;
    case "sign-in":
      redirect(withReturnTo(signInPath, requested));
    case "forbidden":
      if (await owesPasswordChange(cookieHeader)) redirect(withReturnTo(passwordChangePath, requested));
      redirect(notAllowedPath);
    case "fault":
      throw new Error(`The admin check answered ${outcome.status}.`);
  }
}
