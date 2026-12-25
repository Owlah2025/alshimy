"use client";

import * as React from "react";
import { hasAccountMark } from "./account-mark";
import { subscribeToSession } from "./session";
import { signInPath } from "./surface-access";

function subscribe(changed: () => void): () => void {
  const leave = subscribeToSession(changed);
  // Somebody signed in or out in another tab.
  window.addEventListener("storage", changed);
  return () => {
    leave();
    window.removeEventListener("storage", changed);
  };
}

/**
 * Where «حسابي» leads: to the account in a browser with the mark of a student, else to the sign-in page (research R6). It asks
 * the server nothing, and the page that the server sends is the same for everybody.
 */
export function useAccountHref(account: string): string {
  return React.useSyncExternalStore(subscribe, () => (hasAccountMark() ? account : signInPath), () => signInPath);
}
