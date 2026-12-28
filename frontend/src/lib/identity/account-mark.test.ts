import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";

import { ACCOUNT_LISTENING_KEY, LISTENING_KEY, PLAYER_KEY } from "../player/listening-keys";
import { accountMark, checkAccount, forgetAccount, hasAccountMark, leaveAccount, markAccount, onLeavingAccount, resetAccountForTest } from "./account-mark";
import { clearSession, resetSessionForTest, setSession, type AuthenticatedSession } from "./session";

const kept = new Map<string, string>();
/** What this tab alone keeps. */
const ofTheTab = new Map<string, string>();
beforeEach(() => {
  kept.clear();
  ofTheTab.clear();
  resetAccountForTest();
  resetSessionForTest();
  (globalThis as { window?: unknown }).window = {
    localStorage: {
      getItem: (key: string) => kept.get(key) ?? null,
      setItem: (key: string, value: string) => void kept.set(key, value),
      removeItem: (key: string) => void kept.delete(key),
    },
    sessionStorage: {
      get length() {
        return ofTheTab.size;
      },
      key: (at: number) => [...ofTheTab.keys()][at] ?? null,
      removeItem: (key: string) => void ofTheTab.delete(key),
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

// FR-015: what this device keeps of an account goes with the mark, however it ends.
test("what the account listened to goes with its mark, and what the visitor had stays", () => {
  kept.set(LISTENING_KEY, "the visitor's");
  markAccount("STUDENT");
  for (const end of [clearSession, () => markAccount("ADMIN")]) {
    markAccount("STUDENT");
    kept.set(ACCOUNT_LISTENING_KEY, "the account's");
    kept.set(PLAYER_KEY, "a lesson of the account");
    end();
    assert.deepEqual([...kept], [[LISTENING_KEY, "the visitor's"]]);
  }
});

test("the lesson that a visitor without an account left in the player survives a question that was answered with no", () => {
  kept.set(PLAYER_KEY, "a lesson");
  clearSession();
  assert.equal(kept.get(PLAYER_KEY), "a lesson");
  // Signing in takes it along; it belongs to the account from then on.
  markAccount("STUDENT");
  assert.equal(kept.get(PLAYER_KEY), "a lesson");
});

test("somebody who signs in where a mark was left finds nothing of the one before", () => {
  markAccount("STUDENT");
  kept.set(ACCOUNT_LISTENING_KEY, "the first one's");
  kept.set(PLAYER_KEY, "a lesson of the first one");
  markAccount("STUDENT");
  assert.deepEqual([...kept.keys()], ["alshimy.account.v1"]);
});

/** Another tab writes its mark: this one is only told by the storage. */
const elsewhere = (mark: string | null) => (mark === null ? kept.delete("alshimy.account.v1") : kept.set("alshimy.account.v1", mark));

test("a tab finds out that the account it began with is gone, once, and is told before it goes by the new one", () => {
  for (const next of [null, "2"]) {
    elsewhere("1");
    resetAccountForTest();
    const told: unknown[] = [];
    const off = onLeavingAccount((elsewhereToo) => void told.push([elsewhereToo, checkAccount()]));
    assert.equal(checkAccount(), true);
    elsewhere(next);
    assert.equal(checkAccount(), false);
    // While it is told nothing may be written yet.
    assert.deepEqual(told, [[true, false]]);
    assert.deepEqual([checkAccount(), told.length, accountMark()], [true, 1, next]);
    off();
  }
});

test("what was typed into an exam goes with the account, at every way out (FR-015)", () => {
  const typed = "alshimy.paper.v1.an-attempt";
  const ways: Record<string, () => void> = {
    "signing out here": forgetAccount,
    "somebody else signs in here": () => markAccount("STUDENT"),
    "signing out in another tab": () => {
      elsewhere(null);
      checkAccount();
    },
  };
  for (const [way, leave] of Object.entries(ways)) {
    elsewhere("1");
    resetAccountForTest();
    checkAccount();
    ofTheTab.set(typed, "an essay");
    ofTheTab.set("alshimy.code.v1.signup", "a code");
    checkAccount();
    assert.equal(ofTheTab.has(typed), true, way);
    leave();
    assert.deepEqual([...ofTheTab.keys()], ["alshimy.code.v1.signup"], way);
  }
});

test("a tab that began without an account goes on when somebody signs in elsewhere", () => {
  let told = 0;
  onLeavingAccount(() => void (told += 1));
  assert.equal(checkAccount(), true);
  elsewhere("1");
  assert.deepEqual([checkAccount(), told], [true, 0]);
  elsewhere(null);
  assert.deepEqual([checkAccount(), told], [false, 1]);
});

test("a tab that signs in or out itself is not told of another", () => {
  let told = 0;
  onLeavingAccount(() => void (told += 1));
  checkAccount();
  markAccount("STUDENT");
  assert.equal(checkAccount(), true);
  forgetAccount();
  assert.deepEqual([checkAccount(), told], [true, 0]);
});

test("signing out here tells first, waits for what is still sent, and not for ever", async () => {
  markAccount("STUDENT");
  const order: string[] = [];
  onLeavingAccount(async (elsewhereToo) => {
    order.push(`told ${elsewhereToo} ${checkAccount()}`);
    await Promise.resolve();
    order.push("sent");
  });
  await leaveAccount();
  assert.deepEqual(order, ["told false true", "sent"]);
  onLeavingAccount(() => new Promise(() => {}));
  onLeavingAccount(() => Promise.reject(new Error("away")));
  await leaveAccount(10);
});
