import assert from "node:assert/strict";
import { test } from "node:test";
import { startedAgo } from "./minutes-ago";

test("the time since the start, in the Arabic number groups", () => {
  const now = Date.parse("2026-12-18T09:00:00Z");
  const minute = 60_000;
  for (const [passed, words] of [
    [-5 * minute, "بدأ الآن"],
    [59_000, "بدأ الآن"],
    [minute, "بدأ منذ دقيقة"],
    [2 * minute + 59_000, "بدأ منذ دقيقتين"],
    [3 * minute, "بدأ منذ 3 دقائق"],
    [10 * minute, "بدأ منذ 10 دقائق"],
    [14 * minute, "بدأ منذ 14 دقيقة"],
    [59 * minute, "بدأ منذ 59 دقيقة"],
    [60 * minute, "بدأ منذ ساعة"],
    [119 * minute, "بدأ منذ ساعة"],
    [120 * minute, "بدأ منذ ساعتين"],
    [180 * minute, "بدأ منذ 3 ساعات"],
    [660 * minute, "بدأ منذ 11 ساعة"],
  ] as const) {
    assert.equal(startedAgo(new Date(now - passed).toISOString(), now), words, `${passed / minute} minutes`);
  }
  assert.equal(startedAgo("not a time", now), "بدأ الآن");
});
