"use client";

import * as React from "react";
import { usePathname } from "next/navigation";
import { getSession } from "@/lib/api/identity";
import { ProblemError } from "@/lib/api/problem";
import { usesSession } from "./restricted-navigation";
import { clearSession, getSessionResolution, setSession } from "./session";

let asking = false;

/** Asks once who is signed in, unless this page load already knows. */
async function resolveSession(): Promise<void> {
  if (asking || getSessionResolution() !== "UNRESOLVED") return;
  asking = true;
  try {
    const session = await getSession();
    // Signing in or out meanwhile is newer than this answer.
    if (getSessionResolution() === "UNRESOLVED") setSession(session);
  } catch (error) {
    // Only the API's 401 means "signed out". When it is busy or away the question stays open, so an
    // admin is not sent to sign in while their session is good.
    const signedOut = error instanceof ProblemError && error.problem.status === 401;
    if (signedOut && getSessionResolution() === "UNRESOLVED") clearSession();
  } finally {
    asking = false;
  }
}

/**
 * Restores the in-memory session when a page load first reaches a page that acts on it.
 *
 * The session credential lives in an `HttpOnly` cookie that JavaScript cannot
 * read, and the CSRF token is deliberately never persisted, so after a reload
 * the browser has authority it cannot see. One resolve call rehydrates both the
 * display state and the memory-only token. This read does not rotate the
 * credential or extend idle expiry.
 *
 * A failure must stay silent: the resolve route returns the same shape for a
 * missing, expired, revoked, and never-existing credential, and surfacing it
 * would turn a normal guest visit into an error.
 */
export function SessionRehydrator() {
  const pathname = usePathname();
  const needed = pathname ? usesSession(pathname) : false;
  React.useEffect(() => {
    if (needed) void resolveSession();
  }, [needed, pathname]);
  return null;
}
