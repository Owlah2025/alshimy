import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";

import { forgetAccount, hasAccountMark, markAccount } from "./account-mark";
import { clearSession, resetSessionForTest, setSession, type AuthenticatedSession } from "./session";

const kept = new Map<string, string>();
beforeEach(() => {
  kept.clear();
  resetSessionForTest();
  (globalThis as { window?: unknown }).window = {
    localStorage: {
      getItem: (key: string) => kept.get(key) ?? null,
      setItem: (key: string, value: string) => void kept.set(key, value),
      removeItem: (key: string) => void kept.delete(key),
    },
  };
});
afterEach(() => {
  delete (globalThis as { window?: unknown }).window;
});

const session = (role: "STUDENT" | "ADMIN"): AuthenticatedSession => ({
  status: "AUTHENTICATED",
  role,
  display_name: "نورة أحمد محمود",
  csrf_token: "secret",
  idle_expires_at: "2026-09-01T12:00:00Z",
  absolute_expires_at: "2026-09-01T12:00:00Z",
});

test("a student who signs in leaves a mark that says nothing about them (research R6)", () => {
  assert.equal(hasAccountMark(), false);
  markAccount("STUDENT");
  const [first] = kept.values();
  assert.deepEqual([...kept.keys()], ["alshimy.account.v1"]);
  assert.match(first, /^\d+$/);
  markAccount("STUDENT");
  assert.notEqual([...kept.values()][0], first, "each time a new number, so another tab can tell");
  assert.equal(hasAccountMark(), true);
});

test("an admin leaves none, and takes the one of a student away", () => {
  markAccount("STUDENT");
  markAccount("ADMIN");
  assert.equal(hasAccountMark(), false);
});

test("a session that is only read again keeps the mark, and writes a lost one", () => {
  markAccount("STUDENT");
  const [before] = kept.values();
  setSession(session("STUDENT"));
  assert.equal([...kept.values()][0], before);
  forgetAccount();
  setSession(session("STUDENT"));
  assert.equal(hasAccountMark(), true);
});

test("signing out and a session that is over take it away", () => {
  markAccount("STUDENT");
  clearSession();
  assert.equal(hasAccountMark(), false);
});

test("a browser that keeps nothing is one without a mark", () => {
  (globalThis as { window?: unknown }).window = {
    get localStorage() {
      throw new Error("refused");
    },
  };
  markAccount("STUDENT");
  assert.equal(hasAccountMark(), false);
  forgetAccount();
});
