import assert from "node:assert/strict";
import { test } from "node:test";
import type { ExamQuestion } from "../api/admin-exams";
import { askedAs } from "./preview";

const draft: ExamQuestion[] = [
  { id: "e", kind: "essay", text: "سؤال تجريبي 1", points: 5, max_length: 1500, notes: "[نقاط الإجابة النموذجية]" },
  { id: "c", kind: "choice", text: "سؤال تجريبي 2", options: [{ id: "a", text: "اختيار 1" }, { id: "b", text: "" }], right: "a", explanation: "شرح تجريبي" },
  { id: "t", kind: "true_false", text: "سؤال تجريبي 3", right: "true", explanation: null },
];

test("the preview has the questions as a student gets them, with nothing that belongs to the answer", () => {
  assert.deepEqual(askedAs(draft, false), [
    { id: "e", kind: "essay", text: "سؤال تجريبي 1", points: 5, max_length: 1500 },
    { id: "c", kind: "choice", text: "سؤال تجريبي 2", points: 1, options: [{ id: "a", text: "اختيار 1" }, { id: "b", text: "" }] },
    { id: "t", kind: "true_false", text: "سؤال تجريبي 3", points: 1 },
  ]);
});

test("with a mixed order the essays stand at the end, as the server puts them", () => {
  assert.deepEqual(askedAs(draft, true).map(({ id }) => id), ["c", "t", "e"]);
});
