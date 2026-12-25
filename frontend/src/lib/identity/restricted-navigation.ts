/**
 * Which surfaces a principal that still owes a password change may not enter.
 *
 * The authoritative control is the server: a CHANGE_REQUIRED principal is
 * refused every capability except changing its password and ending its session,
 * whatever the browser does. This module exists because being refused is not
 * the same as being told why. Without it a bootstrap admin signs in, lands on
 * an admin screen, and watches every panel fail with no way forward.
 *
 * So this is a deny-list of signed-in surfaces rather than an allow-list of
 * public ones. A restricted visitor is redirected off the screens that would
 * only produce refusals, and is left alone on the public pages and the identity
 * screens — including sign-out, which must stay reachable.
 */

import { passwordChangePath } from "./return-to";

/** Path segments that name a signed-in surface: the admin area and the student's account. */
const privilegedSegments = ["admin", "me"];

/** Reports whether a path is a signed-in surface that a restricted principal should be moved off. */
export function isPrivilegedSurface(pathname: string): boolean {
  if (!pathname.startsWith("/")) return false;
  const first = pathname.split("/").filter(Boolean)[0];
  return first !== undefined && privilegedSegments.includes(first);
}

/**
 * Whether a page acts on who is signed in. Only these ask the API for the session when they load:
 * the answer is of no use to the public pages, and the question spends a rate budget the whole site
 * shares, so visitors reading lessons would otherwise use up what the admin area needs.
 */
export function usesSession(pathname: string): boolean {
  return isPrivilegedSurface(pathname) || pathname === passwordChangePath;
}

/** Where a student writes: there the question is asked until the API answers it (spec 007, research R6). */
export function asksAgain(pathname: string): boolean {
  return pathname === "/me" || pathname.startsWith("/me/");
}
