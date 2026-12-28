import assert from "node:assert/strict";
import { test } from "node:test";
import { formatFullDate, formatLessonDate } from "./lesson-date";
import { relativeDay, todayInCairo, wholeDayInCairo } from "./relative-day";

test("a lesson's date never moves to another day", () => {
  const zone = process.env.TZ;
  try {
    for (const name of ["Africa/Cairo", "America/Los_Angeles", "Pacific/Kiritimati", "UTC"]) {
      process.env.TZ = name;
      assert.equal(formatLessonDate("2026-12-02", "2026-12-22"), "2 ديسمبر", name);
      assert.equal(formatFullDate("2026-03-12"), "12 مارس 2026", name);
      assert.equal(relativeDay("2026-12-20", "2026-12-22"), "منذ يومين", name);
    }
  } finally {
    if (zone === undefined) delete process.env.TZ;
    else process.env.TZ = zone;
  }
});

test("a date of another year says its year", () => {
  assert.equal(formatLessonDate("2025-12-31", "2026-01-01"), "31 ديسمبر 2025");
  assert.throws(() => formatLessonDate("2026-13-01", "2026-12-22"));
  assert.throws(() => formatLessonDate("2026-12-02T00:00:00Z", "2026-12-22"));
});

test("the last ten days are written in words", () => {
  const today = "2026-01-05";
  const written: Record<string, string> = {
    "2026-01-06": "6 يناير",
    "2026-01-05": "اليوم",
    "2026-01-04": "أمس",
    "2026-01-03": "منذ يومين",
    "2026-01-02": "منذ 3 أيام",
    "2025-12-31": "منذ 5 أيام",
    "2025-12-29": "منذ أسبوع",
    "2025-12-26": "منذ 10 أيام",
    "2025-12-25": "25 ديسمبر 2025",
  };
  for (const [date, words] of Object.entries(written)) assert.equal(relativeDay(date, today), words);
});

test("the day changes at midnight in Cairo, in winter and in summer", () => {
  assert.equal(todayInCairo(new Date("2026-12-22T21:59:59Z")), "2026-12-22");
  assert.equal(todayInCairo(new Date("2026-12-22T22:00:00Z")), "2026-12-23");
  assert.equal(todayInCairo(new Date("2026-07-10T20:59:59Z")), "2026-07-10");
  assert.equal(todayInCairo(new Date("2026-07-10T21:00:00Z")), "2026-07-11");
});

test("the whole day is the one in Cairo", () => {
  assert.equal(wholeDayInCairo(new Date("2026-12-18T21:59:59Z")), "الجمعة 18 ديسمبر 2026");
  assert.equal(wholeDayInCairo(new Date("2026-12-18T22:00:00Z")), "السبت 19 ديسمبر 2026");
});
