import { forgetPapers } from "../exams/paper-box";
import { ACCOUNT_LISTENING_KEY, PLAYER_KEY } from "../player/listening-keys";
import type { SessionRole } from "./return-to";

/**
 * The mark that a student signed in on this device (research R6). Only a browser with it asks on the public pages who is
 * signed in, so a visitor without an account sends nothing. It is a number made up at each sign-in, so that another tab
 * can tell, and says nothing about who; one that somebody made up leads to one question more.
 *
 * What the device keeps of the account goes with it, at every way out (FR-015).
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

/** The mark that this tab goes by: the one it began with, or made itself. Another tab can have changed it since. */
let own: string | null | undefined;

export function accountMark(): string | null {
  return inStorage((storage) => storage.getItem(KEY));
}

export function hasAccountMark(): boolean {
  return accountMark() !== null;
}

function clear(): void {
  inStorage((storage) => {
    // Without a mark the lesson in the player is a visitor's own.
    if (storage.getItem(KEY) !== null) storage.removeItem(PLAYER_KEY);
    storage.removeItem(ACCOUNT_LISTENING_KEY);
    storage.removeItem(KEY);
  });
  forgetPapers();
}

/** At each sign-in. An admin has the panel, which asks anyway, and takes the place of a student. */
export function markAccount(role: SessionRole): void {
  clear();
  if (role === "STUDENT") inStorage((storage) => storage.setItem(KEY, String(crypto.getRandomValues(new Uint32Array(1))[0])));
  own = accountMark();
}

export function forgetAccount(): void {
  clear();
  own = null;
}

/** Told while the account still stands, or, when another tab ended it, before this tab goes by what is there now. */
type Leaving = (elsewhere: boolean) => void | Promise<void>;
const listeners = new Set<Leaving>();
let leaving = false;

export function onLeavingAccount(listener: Leaving): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

/**
 * Whether what this tab holds belongs to who is signed in on this device now (research R7). Another tab can have signed out,
 * and somebody else in: then everybody here is told once, this tab goes by the new mark from then on, and the answer is no.
 * A tab that began without an account goes on.
 */
export function checkAccount(): boolean {
  if (leaving) return false;
  const now = accountMark();
  const before = own;
  if (before === undefined || before === null || before === now) {
    own = now;
    return true;
  }
  leaving = true;
  try {
    listeners.forEach((listener) => void listener(true));
  } finally {
    leaving = false;
    own = accountMark();
    forgetPapers();
  }
  return false;
}

/** Before this tab signs out: the player closes, and what the account has not heard yet is sent. It never waits long. */
export async function leaveAccount(longest = 2000): Promise<void> {
  const told = Promise.allSettled([...listeners].map(async (listener) => listener(false)));
  let timer: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([told, new Promise((go) => (timer = setTimeout(go, longest)))]);
  clearTimeout(timer);
}

/** Test-only reset so one module instance cannot leak state between cases. */
export function resetAccountForTest(): void {
  own = undefined;
  listeners.clear();
}
