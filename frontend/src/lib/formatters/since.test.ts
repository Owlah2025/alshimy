import assert from "node:assert/strict";
import test from "node:test";
import { since } from "./since";

test("how long ago is said in the admin's words", () => {
  const now = new Date("2026-01-10T12:00:00Z");
  const cases: [seconds: number, words: string][] = [
    // A clock that is a little behind the server's.
    [-5, "دلوقتي"],
    [9, "دلوقتي"],
    [10, "من 10 ثواني"],
    [40, "من 40 ثانية"],
    [60, "من دقيقة"],
    [150, "من دقيقتين"],
    [10 * 60, "من 10 دقايق"],
    [12 * 60, "من 12 دقيقة"],
    [3_600, "من ساعة"],
    [2 * 3_600, "من ساعتين"],
    [5 * 3_600, "من 5 ساعات"],
    [23 * 3_600, "من 23 ساعة"],
    [86_400, "من يوم"],
    [3 * 86_400, "من 3 أيام"],
    [30 * 86_400, "من 30 يوم"],
  ];
  for (const [seconds, words] of cases) assert.equal(since(new Date(now.getTime() - seconds * 1000), now), words, String(seconds));
});
