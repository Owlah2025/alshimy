import assert from "node:assert/strict";
import test, { beforeEach } from "node:test";
import { ProblemError } from "../api/problem";
import { askWhoIsSignedIn } from "./session-question";
import { clearSession, getSessionResolution, getSessionView, resetSessionForTest, setSession, type AuthenticatedSession } from "./session";

const session: AuthenticatedSession = {
  status: "AUTHENTICATED",
  role: "STUDENT",
  display_name: "سارة أحمد محمود",
  csrf_token: "token",
  idle_expires_at: "2026-12-26T00:00:00Z",
  absolute_expires_at: "2027-01-01T00:00:00Z",
};
const refused = (status: number) => new ProblemError({ type: "about:blank", title: "Refused", status, code: "X" });
const running = () => new AbortController().signal;

/** Answers one after the other, and what was waited for between them. */
function answers(...list: (AuthenticatedSession | Error)[]) {
  const waited: number[] = [];
  return {
    waited,
    ask: async () => {
      const next = list.shift();
      if (!next) throw new Error("asked once too often");
      if (next instanceof Error) throw next;
      return next;
    },
    wait: async (seconds: number) => void waited.push(seconds),
    left: () => list.length,
  };
}

beforeEach(resetSessionForTest);

test("an answer is kept, and a 401 is the only one that means signed out", async () => {
  await askWhoIsSignedIn({ again: true, signal: running(), ...answers(session) });
  assert.equal(getSessionView()?.display_name, session.display_name);
  resetSessionForTest();
  await askWhoIsSignedIn({ again: true, signal: running(), ...answers(refused(401)) });
  assert.equal(getSessionResolution(), "ANONYMOUS");
});

test("without an answer the question is asked again after 1, 2, 4, 8, 8 seconds", async () => {
  const line = answers(refused(429), refused(503), new TypeError("Failed to fetch"), refused(500), refused(403), session);
  await askWhoIsSignedIn({ again: true, signal: running(), ...line });
  assert.deepEqual(line.waited, [1, 2, 4, 8, 8]);
  assert.equal(getSessionResolution(), "AUTHENTICATED");
});

test("other pages ask once, and leave the question open", async () => {
  const line = answers(refused(503), session);
  await askWhoIsSignedIn({ again: false, signal: running(), ...line });
  assert.equal(line.left(), 1);
  assert.equal(getSessionResolution(), "UNRESOLVED");
});

test("whoever leaves the page is not asked about any more", async () => {
  const left = new AbortController();
  const line = answers(refused(503), session);
  await askWhoIsSignedIn({ again: true, signal: left.signal, ...line, wait: async () => left.abort() });
  assert.equal(line.left(), 1);
});

test("signing in or out meanwhile is newer than the answer", async () => {
  await askWhoIsSignedIn({
    again: true, signal: running(), wait: async () => {},
    ask: async () => {
      clearSession();
      return session;
    },
  });
  assert.equal(getSessionResolution(), "ANONYMOUS");
  resetSessionForTest();
  await askWhoIsSignedIn({
    again: true, signal: running(), wait: async () => {},
    ask: async () => {
      setSession(session);
      throw refused(401);
    },
  });
  assert.equal(getSessionResolution(), "AUTHENTICATED");
  // Known already: nothing is asked.
  await askWhoIsSignedIn({ again: true, signal: running(), ...answers() });
});
