import "server-only";

import { cache } from "react";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import { passwordChangePath, withReturnTo } from "./return-to";
import { signInPath } from "./surface-access";
import { carriesSession, outcomeOfPing, visitorAddress } from "./admin-gate";

/** The request header `src/middleware.ts` sets to the path being rendered. */
export const pathnameHeader = "x-alshimy-pathname";

/** Where the not-allowed page lives (inside the public layout). */
export const notAllowedPath = "/not-allowed";

/** The API as the Next server reaches it: the compose service, or the local API in development. */
export function apiOrigin(): string {
  return (process.env.ALSHIMY_API_ORIGIN ?? "http://127.0.0.1:8080").replace(/\/$/, "");
}

/** One GET to the API with the visitor's own cookies and address. */
export async function apiRequest(path: string, cookieHeader: string): Promise<Response> {
  const address = visitorAddress((await headers()).get("x-forwarded-for"));
  return fetch(`${apiOrigin()}/api/v1${path}`, {
    method: "GET",
    cache: "no-store",
    redirect: "manual",
    headers: {
      Accept: "application/json, application/problem+json",
      "Accept-Language": "ar",
      ...(cookieHeader ? { Cookie: cookieHeader } : {}),
      ...(address ? { "X-Forwarded-For": address } : {}),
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

type Visitor = { requested: string; cookieHeader: string };

/** The visitor's cookies and the page they asked for. One with no session goes to sign in unasked. */
async function currentVisitor(): Promise<Visitor> {
  return visitorOf((await headers()).get(pathnameHeader) ?? "/admin");
}

/** The same for a page that knows its own address. */
export async function visitorOf(requested: string): Promise<Visitor> {
  const jar = (await cookies()).getAll();
  if (!carriesSession(jar.map((cookie) => cookie.name))) redirect(withReturnTo(signInPath, requested));
  return { requested, cookieHeader: jar.map((cookie) => `${cookie.name}=${cookie.value}`).join("; ") };
}

/**
 * Sends away a visitor the API refused: 401 to sign-in, carrying the page they asked for; 403 to the
 * password-change screen when the credential is restricted, else to the not-allowed page. Any other
 * status is a fault, so the area fails closed.
 */
async function turnAway(status: number, { requested, cookieHeader }: Visitor): Promise<never> {
  const outcome = outcomeOfPing(status);
  if (outcome.kind === "sign-in") redirect(withReturnTo(signInPath, requested));
  if (outcome.kind === "forbidden") {
    if (await owesPasswordChange(cookieHeader)) redirect(withReturnTo(passwordChangePath, requested));
    redirect(notAllowedPath);
  }
  throw new Error(`The admin API answered ${status}.`);
}

/**
 * The admin gate (`contracts/ui-routes.md`). Asks the API with the visitor's own cookies whether
 * they may do admin work, and renders nothing of the admin area until the answer is 204.
 *
 * The API stays the authorization boundary; this only decides what the browser is shown.
 */
export const requireAdmin = cache(async (): Promise<void> => {
  const visitor = await currentVisitor();
  let status: number;
  try {
    status = (await apiRequest("/admin/ping", visitor.cookieHeader)).status;
  } catch {
    throw new Error("The admin check could not reach the API.");
  }
  if (status !== 204) await turnAway(status, visitor);
});

/**
 * One admin read while a page renders. The API checks the session, the capability and the role on
 * the read itself, so its own answer is the gate and `/admin/ping` is not asked as well. That
 * question spends a rate budget all admins share, and asking it on every click used it up.
 */
export function adminRead(path: string): Promise<Response> {
  return gatedRead(`/admin${path}`);
}

/**
 * The same for an address outside `/admin/` that the API opens to admins only. `conflicts`: the page has something to say
 * when the record is not to be read now.
 */
export async function gatedRead(path: string, { conflicts = false } = {}): Promise<Response> {
  const visitor = await currentVisitor();
  const response = await apiRequest(path, visitor.cookieHeader);
  if (response.ok || response.status === 404 || (conflicts && response.status === 409)) return response;
  return turnAway(response.status, visitor);
}
