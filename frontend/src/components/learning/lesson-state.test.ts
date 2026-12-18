import assert from "node:assert/strict";
import { test } from "node:test";
import { lessonPlaybackPlan } from "./lesson-state";

test("expired Lesson read models issue no playback and mount no Progress reporter", () => {
  assert.deepEqual(lessonPlaybackPlan("expired"), { mountPlayer: false, mountProgressReporter: false });
  assert.deepEqual(lessonPlaybackPlan("active"), { mountPlayer: true, mountProgressReporter: true });
});

test("an unreleased or temporarily locked Lesson mounts no player, even on an active read", () => {
  assert.deepEqual(lessonPlaybackPlan("active", "available"), { mountPlayer: true, mountProgressReporter: true });
  assert.deepEqual(lessonPlaybackPlan("active", "unreleased"), { mountPlayer: false, mountProgressReporter: false });
  assert.deepEqual(lessonPlaybackPlan("active", "locked"), { mountPlayer: false, mountProgressReporter: false });
  assert.deepEqual(lessonPlaybackPlan("expired", "locked"), { mountPlayer: false, mountProgressReporter: false });
});
