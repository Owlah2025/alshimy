import assert from "node:assert/strict";
import { test } from "node:test";
import type { ExamQuestion } from "../api/admin-exams";
import { formOf, isChanged, moved, newQuestion, pointsToPass, questionOf } from "./question-form";

let made = 0;
const newID = () => `id-${++made}`;

const choice: ExamQuestion = {
  id: "q1",
  kind: "choice",
  text: "سؤال تجريبي 1",
  options: [
    { id: "a", text: "اختيار 1" },
    { id: "b", text: "اختيار 2" },
  ],
  right: "b",
  explanation: null,
};
const essay: ExamQuestion = { id: "q3", kind: "essay", text: "سؤال تجريبي 3", points: 5, max_length: 1500, notes: "[نقاط الإجابة النموذجية]" };

test("a question goes through the form without a change", () => {
  for (const question of [choice, essay, { id: "q2", kind: "true_false", text: "سؤال تجريبي 2", right: "true", explanation: "[توضيح]" } as ExamQuestion]) {
    const form = formOf(question, newID);
    assert.deepEqual(questionOf(form), question);
    assert.equal(isChanged(form, question, newID), false);
  }
});

test("each kind keeps what was written while the admin looks at the others", () => {
  const form = { ...formOf(choice, newID), kind: "essay" as const };
  const sent = questionOf(form);
  assert.deepEqual(sent, { id: "q1", kind: "essay", text: "سؤال تجريبي 1", points: 5, max_length: 1500, notes: null });
  assert.deepEqual(questionOf({ ...form, kind: "choice" }), choice);
  assert.equal(isChanged(form, choice, newID), true);
});

test("the right answer of one kind is never sent with another", () => {
  assert.equal(questionOf({ ...formOf(choice, newID), kind: "true_false" }).kind, "true_false");
  assert.equal((questionOf({ ...formOf(choice, newID), kind: "true_false" }) as { right: string | null }).right, null);
});

test("an option that was left empty is not sent, unless it is the right one or one of the first two", () => {
  const form = formOf(choice, newID);
  const four = { ...form, options: [...form.options, { id: "c", text: "  " }, { id: "d", text: "" }] };
  assert.deepEqual((questionOf(four) as { options: unknown[] }).options, choice.options);
  assert.equal(isChanged(four, choice, newID), false);
  const marked = questionOf({ ...four, rightOption: "d" }) as { options: { id: string }[]; right: string };
  assert.deepEqual([marked.options.map(({ id }) => id), marked.right], [["a", "b", "d"], "d"]);
  const empty = questionOf(formOf(newQuestion(newID), newID)) as { options: { text: string }[] };
  assert.deepEqual(empty.options.map(({ text }) => text), ["", ""]);
});

test("a new question is a choice with four empty options and not changed yet", () => {
  const question = newQuestion(newID);
  const form = formOf(question, newID);
  assert.equal(question.kind, "choice");
  assert.equal(form.options.length, 4);
  assert.equal(new Set([question.id, ...form.options.map(({ id }) => id)]).size, 5);
  assert.equal(isChanged(form, question, newID), false);
  assert.equal(isChanged({ ...form, text: "س" }, question, newID), true);
});

test("a number that nobody can read is no number, so it is not sent", () => {
  const form = formOf(essay, newID);
  assert.equal(questionOf({ ...form, points: "٧" }).kind === "essay" && (questionOf({ ...form, points: "٧" }) as { points: number }).points, 7);
  assert.equal(Number.isNaN((questionOf({ ...form, points: "سبعة" }) as { points: number }).points), true);
  assert.equal(Number.isNaN((questionOf({ ...form, maxLength: "" }) as { max_length: number }).max_length), true);
});

test("a question goes one place up or down, and stays at the ends", () => {
  assert.deepEqual(moved(["a", "b", "c"], "b", -1), ["b", "a", "c"]);
  assert.deepEqual(moved(["a", "b", "c"], "b", 1), ["a", "c", "b"]);
  assert.equal(moved(["a", "b", "c"], "a", -1), null);
  assert.equal(moved(["a", "b", "c"], "c", 1), null);
  assert.equal(moved(["a", "b", "c"], "x", 1), null);
});

test("the points that pass are the ones that the server counts", () => {
  // PointsToPass of backend/internal/exams/rules.go.
  assert.deepEqual([pointsToPass(60, 15), pointsToPass(60, 1), pointsToPass(100, 15), pointsToPass(1, 15), pointsToPass(70, 9)], [9, 1, 15, 1, 7]);
});
