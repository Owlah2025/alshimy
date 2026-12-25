import type { SessionRole } from "./return-to";

/**
 * The mark that a student signed in on this device (research R6). Only a browser with it asks on the public pages who is
 * signed in, so a visitor without an account sends nothing. It is a number made up at each sign-in, so that another tab
 * can tell, and says nothing about who; one that somebody made up leads to one question more.
 */
const KEY = "alshimy.account.v1";

/** The storage of this browser. One that refuses it is a browser without a mark. */
function inStorage<T>(read: (storage: Storage) => T): T | null {
  try {
    return read(window.localStorage);
  } catch {
    return null;
  }
}

export function hasAccountMark(): boolean {
  return inStorage((storage) => storage.getItem(KEY)) !== null;
}

/** At each sign-in. An admin has the panel, which asks anyway, and takes the place of a student. */
export function markAccount(role: SessionRole): void {
  if (role !== "STUDENT") return forgetAccount();
  inStorage((storage) => storage.setItem(KEY, String(crypto.getRandomValues(new Uint32Array(1))[0])));
}

export function forgetAccount(): void {
  inStorage((storage) => storage.removeItem(KEY));
}
