import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";

import { ProblemError } from "../api/problem";
import { strings } from "../strings";
import { accountMessage, clock, codeRefusal, digitsOf, forgetCode, onePress, pendingCode, recallCode, rememberCode, secondsUntil } from "./email-code";

const challenge = {
  challenge_id: "3f1d0a86-6f4a-4a1f-9d0b-2f3a4b5c6d7e",
  masked_email: "s•••@example.com",
  expires_at: "2026-09-01T12:10:00Z",
  resend_available_at: "2026-09-01T12:01:00Z",
  code_length: 6,
  maximum_attempts: 5,
};
const problem = (code: string, status = 400, more = {}) => new ProblemError({ type: "about:blank", title: "x", status, code, ...more });

const kept = new Map<string, string>();
beforeEach(() => {
  kept.clear();
  (globalThis as { window?: unknown }).window = {
    sessionStorage: {
      getItem: (key: string) => kept.get(key) ?? null,
      setItem: (key: string, value: string) => void kept.set(key, value),
      removeItem: (key: string) => void kept.delete(key),
    },
  };
});
afterEach(() => {
  delete (globalThis as { window?: unknown }).window;
});

test("a pasted code is understood with both kinds of digits, spaces and dashes", () => {
  for (const typed of ["482913", " 482 913 ", "482-913", "٤٨٢٩١٣", "٤٨٢ ٩١٣", "۴۸۲۹۱۳", "\u200f482913\u200f", "كود: 482913"]) {
    assert.equal(digitsOf(typed), "482913", typed);
  }
  assert.equal(digitsOf("4829137"), "482913");
  assert.equal(digitsOf("abc"), "");
});

test("the waiting time is written as on the artboard", () => {
  assert.deepEqual([clock(60), clock(42), clock(5), clock(0)], ["1:00", "0:42", "0:05", "0:00"]);
  const now = Date.parse("2026-09-01T12:00:18Z");
  assert.equal(secondsUntil(challenge.resend_available_at, now), 42);
  assert.equal(secondsUntil(challenge.resend_available_at, now + 60_000), 0);
  assert.equal(secondsUntil("nonsense", now), 0);
});

test("a form that waits for its code survives a reload, with the tries that are left and nothing secret", () => {
  const waiting = pendingCode(challenge);
  assert.deepEqual(waiting, { id: challenge.challenge_id, masked: "s•••@example.com", expiresAt: challenge.expires_at, resendAt: challenge.resend_available_at, left: 5 });
  rememberCode("signup", { ...waiting, left: 3 });
  assert.deepEqual(recallCode("signup"), { ...waiting, left: 3 });
  assert.equal(recallCode("reset"), null, "the code of a sign-up is no code of a reset");
  assert.equal(kept.size, 1);
  forgetCode("signup");
  assert.equal(recallCode("signup"), null);
});

test("asking again keeps the address that is shown, and the tries begin again", () => {
  const { masked_email: _, ...again } = challenge;
  assert.deepEqual(pendingCode(again, { ...pendingCode(challenge), left: 1 }), pendingCode(challenge));
});

test("what does not belong in the storage is not taken from it", () => {
  for (const value of ["", "null", "{", "[]", '{"id":7}', '{"id":"x","masked":1,"expiresAt":"z","resendAt":"y","left":5}', '{"id":"x","masked":"a","expiresAt":"z","resendAt":"y","left":"5"}', '{"id":"x","masked":"a","expiresAt":"z","resendAt":"y","left":-1}']) {
    kept.set("alshimy.code.v1.signup", value);
    assert.equal(recallCode("signup"), null, value);
  }
  (globalThis as { window?: unknown }).window = {
    get sessionStorage() {
      throw new Error("refused");
    },
  };
  rememberCode("signup", pendingCode(challenge));
  assert.equal(recallCode("signup"), null);
  forgetCode("signup");
});

test("each refusal of a code leads to its own step", () => {
  assert.deepEqual(codeRefusal(problem("VERIFICATION_CODE_INVALID")), { kind: "wrong" });
  assert.deepEqual(codeRefusal(problem("VERIFICATION_CODE_EXHAUSTED", 429)), { kind: "stopped" });
  assert.deepEqual(codeRefusal(problem("CODE_REQUEST_OVER", 410)), { kind: "over" });
  assert.deepEqual(codeRefusal(problem("CODE_LIMIT_REACHED", 429)), { kind: "says", text: strings.auth.code.limit });
  assert.deepEqual(codeRefusal(new TypeError("no network")), { kind: "says", text: strings.content.errors.connection });
});

test("an account form says what was refused, and never a server's code", () => {
  assert.equal(accountMessage(problem("CODE_LIMIT_REACHED", 429)), "طلبت أكواد كتير النهارده. جرّب بكرة.");
  // Midnight in UTC, on the clock of Cairo.
  assert.equal(
    accountMessage(problem("EMAIL_DAY_FULL", 503, { resume_at: "2026-12-02T00:00:00Z" })),
    `وصلنا لحد الإيميلات النهارده. جرّب بعد الساعة 2:00 ص.`,
  );
  assert.equal(accountMessage(problem("RATE_LIMITED", 429)), strings.auth.recover.limited);
  assert.equal(accountMessage(problem("HUMAN_CHECK_FAILED", 403)), strings.auth.humanCheck.failed);
  for (const code of ["INTERNAL_ERROR", "RATE_LIMITING_UNAVAILABLE", "SOMETHING_NEW"]) {
    assert.equal(accountMessage(problem(code, 503)), strings.content.errors.connection);
  }
});

test("a second press while the first one is on its way does nothing", async () => {
  const press = onePress();
  let runs = 0;
  let end = () => {};
  const first = press(async () => {
    runs += 1;
    await new Promise<void>((resolve) => (end = resolve));
  });
  await press(async () => void (runs += 1));
  assert.equal(runs, 1);
  end();
  await first;
  await press(async () => void (runs += 1));
  assert.equal(runs, 2);
  await assert.rejects(press(async () => Promise.reject(new Error("x"))));
  await press(async () => void (runs += 1));
  assert.equal(runs, 3);
});
