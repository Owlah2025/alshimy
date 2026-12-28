import { getSession } from "../api/identity";
import { ProblemError } from "../api/problem";
import { clearSession, getSessionResolution, setSession, type AuthenticatedSession } from "./session";

/** Seconds before the question is asked again; the last one stays (research R6). */
const PAUSES = [1, 2, 4, 8];

let asking: Promise<AuthenticatedSession> | null = null;

/** One question at a time, however many pages wait for it. */
function askOnce(): Promise<AuthenticatedSession> {
  asking ??= getSession().finally(() => {
    asking = null;
  });
  return asking;
}

type Question = {
  /** Ask until there is an answer: nothing can be sent from this page without the form token that it brings. */
  again: boolean;
  /** Ends when the visitor leaves the page. */
  signal: AbortSignal;
  ask?: () => Promise<AuthenticatedSession>;
  wait?: (seconds: number) => Promise<void>;
};

/**
 * Asks who is signed in, unless this page load already knows. Only the API's 401 means "signed out": when it is busy or away the
 * question stays open, so nobody is sent to sign in while their session is good.
 */
export async function askWhoIsSignedIn({
  again,
  signal,
  ask = askOnce,
  wait = (seconds) => new Promise((go) => setTimeout(go, seconds * 1000)),
}: Question): Promise<void> {
  for (let round = 0; getSessionResolution() === "UNRESOLVED" && !signal.aborted; round += 1) {
    let answer: AuthenticatedSession | "SIGNED_OUT" | null = null;
    try {
      answer = await ask();
    } catch (error) {
      if (error instanceof ProblemError && error.problem.status === 401) answer = "SIGNED_OUT";
    }
    // Signing in or out meanwhile is newer than this answer.
    if (answer && getSessionResolution() === "UNRESOLVED") {
      if (answer === "SIGNED_OUT") clearSession();
      else setSession(answer);
    }
    if (answer || !again) return;
    await wait(PAUSES[Math.min(round, PAUSES.length - 1)]);
  }
}
