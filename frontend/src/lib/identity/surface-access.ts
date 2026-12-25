import { withReturnTo, type SessionRole } from "./return-to";
import type { SessionResolution } from "./session";

/**
 * Where a visitor who cannot use the role area they opened should go instead.
 *
 * The server is the authorization boundary: every admin endpoint refuses a principal of another
 * role, or no principal at all, whatever the browser renders. That boundary holds, but on its own it
 * leaves a signed-out visitor on an admin frame whose every panel fails, instead of being asked to
 * sign in.
 *
 * This decides only the destination. It grants nothing and hides nothing the server would serve.
 *
 * - A visitor with no session is sent to sign in, carrying the page they asked for so they land
 *   there afterwards.
 * - A signed-in principal of another role is left where they are: the page asks the server, and shows
 *   the "not allowed" page or leads to the panel itself (`contracts/ui-routes.md`).
 * - An unresolved session decides nothing yet.
 */
const workspaceRoles: Record<string, SessionRole> = {
  admin: "ADMIN",
  me: "STUDENT",
};

/** The role a path's area belongs to, or null when the path is not a role area. */
export function workspaceRoleOf(pathname: string): SessionRole | null {
  if (!pathname.startsWith("/")) return null;
  const surface = pathname.split("/").filter(Boolean)[0];
  if (!surface) return null;
  return Object.prototype.hasOwnProperty.call(workspaceRoles, surface) ? workspaceRoles[surface] : null;
}

export const signInPath = "/auth/login";

/**
 * The area path a sign-out was started from, while that sign-out is still navigating away.
 *
 * Signing out clears the session first and navigates to `/auth/login?reason=signed-out` second. In
 * between, the guard sees an ANONYMOUS visitor on an admin page and would replace that navigation
 * with `/auth/login?returnTo=<the page>`: the signed-out notice is lost, and the next person to
 * sign in on a shared machine is sent to the previous person's page. The sign-out records where it
 * started, and the guard leaves that one path alone until the visitor has left it.
 */
let signOutPath: string | null = null;

export function noteSignOutFrom(pathname: string): void {
  signOutPath = pathname;
}

/** The path a sign-out started from, cleared once the visitor is somewhere else. */
export function signOutInProgressAt(pathname: string): string | null {
  if (signOutPath !== null && signOutPath !== pathname) signOutPath = null;
  return signOutPath;
}

export function workspaceRedirect(input: {
  /** Path with its query string, exactly as the visitor asked for it. */
  path: string;
  resolution: SessionResolution;
  /** The path a sign-out started from and is still leaving, if any. */
  signingOutFrom?: string | null;
}): string | null {
  const pathname = input.path.split(/[?#]/, 1)[0] ?? "";
  if (workspaceRoleOf(pathname) === null) return null;
  if (input.resolution !== "ANONYMOUS") return null;
  // The visitor chose to leave; their sign-out owns this navigation.
  if (input.signingOutFrom === pathname) return null;
  return withReturnTo(signInPath, input.path);
}
