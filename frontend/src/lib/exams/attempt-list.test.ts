import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { strings } from "../strings";
import { attemptFilters, attemptsHref, attemptView, messageOf, resultOf, stateTag } from "./attempt-list";

test("an address of the list is read back as it was written, and nonsense is the whole list", () => {
  assert.equal(attemptsHref("s"), "/admin/exams/s?tab=attempts");
  for (const state of attemptFilters) {
    for (const page of [1, 7]) {
      const query = Object.fromEntries(new URL(attemptsHref("s", { state, page }), "https://x.example").searchParams);
      assert.deepEqual(attemptView(query), { state, page });
    }
  }
  for (const page of ["0", "-1", "1.5", "x", "", "1000000", ["2", "3"], undefined]) assert.equal(attemptView({ page }).page, 1);
  for (const state of ["graded", "", ["passed"], undefined]) assert.equal(attemptView({ state }).state, "all");
});

test("the filters are those of the server", () => {
  const source = readFileSync(join(process.cwd(), "../backend/internal/exams/attempt_list.go"), "utf8");
  const list = source.slice(source.indexOf("var attemptFilters"), source.indexOf("// Attempts is one page"));
  assert.deepEqual([...list.matchAll(/^\t"(\w*)":/gm)].map(([, name]) => name || "all"), attemptFilters);
});

test("a state has one word, and a result that is looked at again is no verdict", () => {
  const { states } = strings.attemptList;
  const tag = (state: "running" | "waiting" | "graded", passed: boolean | null = null, reopened = false) => stateTag({ state, passed, reopened }).text;
  assert.equal(tag("running"), states.running);
  assert.equal(tag("waiting"), states.waiting);
  assert.equal(tag("waiting", null, true), states.reopened);
  assert.equal(tag("graded", true), states.passed);
  assert.equal(tag("graded", false, true), states.failed);
});

test("points stand there once they are released", () => {
  assert.equal(resultOf({ points: 13, total: 15, percent: 86 }), "13 من 15 (86%)");
  assert.equal(resultOf({ points: 0, total: 15, percent: 0 }), "0 من 15 (0%)");
  assert.equal(resultOf({ points: null, total: 15, percent: null }), null);
});

test("every state of a message in the database has its words", () => {
  const migration = readFileSync(join(process.cwd(), "../backend/internal/db/migrations/0007_accounts_exams.up.sql"), "utf8");
  const known = /exam_notices_status_known CHECK \(status IN \(([^)]*)\)/.exec(migration)?.[1].match(/\w+/g);
  assert.deepEqual([...(known ?? [])].sort(), Object.keys(strings.attemptList.messages).sort());
  assert.equal(messageOf(null), strings.attemptList.noMessage);
  assert.equal(messageOf("sent"), "وصلت");
});
