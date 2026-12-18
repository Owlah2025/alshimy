import assert from "node:assert/strict";
import { test } from "node:test";

import { lessonReleaseActions, lessonReleaseRefusal } from "./lesson-release-model";
import { ProblemError } from "../../lib/api/problem";

test("each release state offers only the moves that can succeed from it", () => {
  assert.deepEqual(lessonReleaseActions("RELEASED"), [
    { to: "LOCKED", kind: "lock" },
    { to: "UNRELEASED", kind: "hold" },
  ]);
  assert.deepEqual(lessonReleaseActions("UNRELEASED"), [{ to: "RELEASED", kind: "release" }]);
  assert.deepEqual(lessonReleaseActions("LOCKED"), [{ to: "RELEASED", kind: "unlock" }]);
  // A Lesson read before release states existed was released.
  assert.deepEqual(lessonReleaseActions(undefined), lessonReleaseActions("RELEASED"));
});

test("the server's refusal is explained by its violation code, and nothing else is guessed", () => {
  const refusal = (code: string) =>
    new ProblemError({ type: "about:blank", title: "Conflict", status: 409, code: "STATE_CONFLICT", errors: [{ code }] });
  assert.equal(lessonReleaseRefusal(refusal("LESSON_ALREADY_RELEASED")), "releaseRefusedServed");
  assert.equal(lessonReleaseRefusal(refusal("LESSON_NOT_LIVE")), "releaseRefusedNotLive");
  assert.equal(lessonReleaseRefusal(refusal("LESSON_NOT_RELEASED")), "releaseRefusedNotReleased");
  assert.equal(lessonReleaseRefusal(refusal("SOMETHING_ELSE")), null);
  assert.equal(lessonReleaseRefusal(new Error("network")), null);
});
