import assert from "node:assert/strict";
import test from "node:test";
import { outcomeOfStudentRead } from "./student-gate";

const student = { role: "STUDENT", password_change_required: false };

test("a student gets the page, and whoever is signed out goes to sign in", () => {
  assert.deepEqual(outcomeOfStudentRead(200, null), { kind: "allow" });
  assert.deepEqual(outcomeOfStudentRead(401, null), { kind: "sign-in" });
});

test("a refused reader goes where they belong", () => {
  assert.deepEqual(outcomeOfStudentRead(403, { role: "ADMIN" }), { kind: "admin" });
  assert.deepEqual(outcomeOfStudentRead(403, { role: "ADMIN", password_change_required: true }), { kind: "password-change" });
  assert.deepEqual(outcomeOfStudentRead(403, { ...student, password_change_required: true }), { kind: "password-change" });
  // The session ended between the two questions.
  assert.deepEqual(outcomeOfStudentRead(403, null), { kind: "sign-in" });
});

test("a student who is refused all the same gets a fault: a way to the sign-in page would lead back here", () => {
  assert.deepEqual(outcomeOfStudentRead(403, student), { kind: "fault", status: 403 });
  assert.deepEqual(outcomeOfStudentRead(403, { role: "SUPPORT" }), { kind: "fault", status: 403 });
});

test("a busy or absent API is a fault and never means signed out", () => {
  for (const status of [204, 302, 404, 429, 500, 503]) assert.deepEqual(outcomeOfStudentRead(status, null), { kind: "fault", status });
});
