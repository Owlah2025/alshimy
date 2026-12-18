import { roleRoot, withReturnTo, type SessionRole } from "./return-to";
import type { SessionResolution } from "./session";

/**
 * Where a visitor who cannot use the role workspace they opened should go instead.
 *
 * The server is the authorization boundary: every Admin, Instructor and Student endpoint refuses a
 * principal of another role, or no principal at all, whatever the browser renders. That boundary
 * holds, but on its own it leaves the visitor on a workspace frame whose every panel fails — a
 * Student who followed an old link to `/ar/admin` saw the Admin sidebar and a column of refusals,
 * and a signed-out visitor on `/ar/learn/dashboard` was told learning was unavailable instead of
 * being asked to sign in.
 *
 * This decides only the destination. It grants nothing and hides nothing the server would serve.
 *
 * - A visitor with no session is sent to sign in, carrying the page they asked for so they land
 *   there afterwards.
 * - A signed-in principal on another role's workspace is sent to their own workspace. Roles do
 *   not overlap on the server (an Administrator is refused Instructor and Student endpoints too),
 *   so no role is allowed onto another's.
 * - An unresolved session decides nothing yet, and a principal with no known workspace is left
 *   where they are rather than guessed into one.
 *
 * `/access` and `/staff` are deliberately not covered: they read one-time invitation tokens from
 * the page address, and a redirect before they run would discard the token.
 */
const workspaceRoles: Record<string, SessionRole> = {
  admin: "ADMIN",
  instructor: "INSTRUCTOR",
  learn: "STUDENT",
};

const locales = ["ar", "en"] as const;
type Locale = (typeof locales)[number];

/** The role a path's workspace belongs to, or null when the path is not a role workspace. */
export function workspaceRoleOf(pathname: string): SessionRole | null {
  if (!pathname.startsWith("/")) return null;
  const segments = pathname.split("/").filter(Boolean);
  const first = segments[0];
  const surface = (locales as readonly string[]).includes(first ?? "") ? segments[1] : first;
  if (!surface) return null;
  return Object.prototype.hasOwnProperty.call(workspaceRoles, surface) ? workspaceRoles[surface] : null;
}

export const signInPath = "/auth/login";

/**
 * A Course or Lesson page in the Student workspace (`/learn/courses/...`).
 *
 * These pages own a uniform denial (D-063, T042): a Student whose access ended, whose grant was
 * revoked, or whose Account was suspended mid-session all see the same generic "Learning is
 * unavailable" page, which names no cause. A suspended Account's session resolves exactly like no
 * session at all (the resolve route returns one shape for every refusal), so redirecting an
 * ANONYMOUS visitor here to sign in would set a suspension apart from every other denial. These
 * pages are therefore left to their own unavailable state for a visitor with no session.
 */
function isLearningContentPath(pathname: string): boolean {
  const segments = pathname.split("/").filter(Boolean);
  const rest = (locales as readonly string[]).includes(segments[0] ?? "") ? segments.slice(1) : segments;
  return rest[0] === "learn" && rest[1] === "courses";
}

/**
 * The workspace path a sign-out was started from, while that sign-out is still navigating away.
 *
 * Signing out clears the session first and navigates to `/auth/login?reason=signed-out` second. In
 * between, the guard sees an ANONYMOUS visitor on a workspace and would replace that navigation
 * with `/auth/login?returnTo=<the workspace>`: the signed-out notice is lost, and the next person to
 * sign in on a shared machine is sent to the previous person's workspace. The sign-out records
 * where it started, and the guard leaves that one path alone until the visitor has left it.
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
  role: SessionRole | null;
  locale: Locale;
  /** The path a sign-out started from and is still leaving, if any. */
  signingOutFrom?: string | null;
}): string | null {
  const pathname = input.path.split(/[?#]/, 1)[0] ?? "";
  const owner = workspaceRoleOf(pathname);
  if (owner === null) return null;
  if (input.resolution === "ANONYMOUS") {
    // The visitor chose to leave; their sign-out owns this navigation.
    if (input.signingOutFrom === pathname) return null;
    if (isLearningContentPath(pathname)) return null;
    return withReturnTo(signInPath, input.path);
  }
  if (input.resolution !== "AUTHENTICATED" || input.role === null) return null;
  if (input.role === owner) return null;
  return roleRoot(input.role, input.locale);
}
