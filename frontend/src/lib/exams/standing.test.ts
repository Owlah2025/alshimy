import assert from "node:assert/strict";
import { test } from "node:test";
import type { MyExam } from "../api/attempts";
import { examOf, lineOf, standingLine } from "./standing";

const mine = (over: Partial<MyExam>): MyExam => ({
  series: { title: "سلسلة تجريبية", slug: "one" },
  state: "open",
  attempts_used: 0,
  attempts_left: 3,
  best: null,
  running: null,
  attempts: [],
  ...over,
});
const best = (percent: number, passed: boolean) => ({ id: "a", points: 1, total: 2, percent, passed });
const line = { id: "a", number: 1, state: "graded", remaining_ms: null, submitted_at: null, percent: 45, passed: false, reopened: false } as const;

test("a card says where the student is (contracts/ui-routes.md)", () => {
  assert.equal(standingLine(mine({})), null, "the card names all attempts already");
  assert.equal(standingLine(mine({ attempts_used: 1, attempts_left: 2, best: best(45, false) })), "باقي لك محاولتين");
  assert.equal(standingLine(mine({ state: "running", running: "a" })), null, "the button says it");
  assert.equal(standingLine(mine({ state: "waiting" })), "بانتظار التصحيح");
  assert.equal(standingLine(mine({ state: "passed", best: best(80, true) })), "ناجح · 80%");
  assert.equal(standingLine(mine({ state: "no_attempts", best: best(45, false) })), "خلّصت محاولاتك · أفضل نتيجة 45%");
  assert.equal(standingLine(mine({ state: "no_attempts" })), "خلّصت محاولاتك");
  assert.equal(standingLine(mine({ state: "closed" })), null);
});

test("a result that somebody looks at again is not called waiting", () => {
  assert.equal(standingLine(mine({ state: "waiting", attempts: [{ ...line, state: "waiting", percent: null, passed: null, reopened: true }] })), "بتتراجع");
});

test("an attempt in the list of «حسابي»", () => {
  assert.equal(lineOf(line), "45% · لم تنجح");
  assert.equal(lineOf({ ...line, percent: 80, passed: true }), "80% · ناجح");
  assert.equal(lineOf({ ...line, state: "waiting", percent: null, passed: null }), "بانتظار التصحيح");
  assert.equal(lineOf({ ...line, state: "waiting", percent: null, passed: null, reopened: true }), "بتتراجع");
  assert.equal(lineOf({ ...line, state: "running", percent: null, passed: null }), "كمّل الاختبار");
});

test("the exam of a series is found by its slug, never one of a series that is not public", () => {
  const list = [mine({ series: { title: "x", slug: null } }), mine({})];
  assert.equal(examOf(list, "one"), list[1]);
  assert.equal(examOf(list, "two"), null);
});
