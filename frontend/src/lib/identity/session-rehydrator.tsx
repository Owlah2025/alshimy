"use client";

import * as React from "react";
import { usePathname } from "next/navigation";
import { checkAccount, onLeavingAccount } from "./account-mark";
import { asksAgain, usesSession } from "./restricted-navigation";
import { dropSession } from "./session";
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
  // A student signed out in another tab (spec 007, FR-015): nothing of the account stays in this one either.
  React.useEffect(() => {
    const off = onLeavingAccount((elsewhere) => {
      if (!elsewhere) return;
      dropSession();
      if (asksAgain(window.location.pathname)) window.location.reload();
    });
    const look = () => void checkAccount();
    window.addEventListener("storage", look);
    window.addEventListener("pageshow", look);
    return () => {
      off();
      window.removeEventListener("storage", look);
      window.removeEventListener("pageshow", look);
    };
  }, []);
  return null;
}
