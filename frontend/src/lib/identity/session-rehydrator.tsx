"use client";

import * as React from "react";
import { usePathname } from "next/navigation";
import { asksAgain, usesSession } from "./restricted-navigation";
import { askWhoIsSignedIn } from "./session-question";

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
  const again = pathname ? asksAgain(pathname) : false;
  React.useEffect(() => {
    if (!needed) return;
    const left = new AbortController();
    void askWhoIsSignedIn({ again, signal: left.signal });
    return () => left.abort();
  }, [needed, again, pathname]);
  return null;
}
