import assert from "node:assert/strict";
import { test } from "node:test";
import { formatDate, formatDay, formatMoment } from "./date";

test("a date is written in Arabic with Western digits", () => {
  const written = formatDate("2026-12-18T09:00:00Z");
  assert.match(written, /2026/);
  assert.doesNotMatch(written, /[٠-٩]/);
});

test("an unreadable value is a dash, not Invalid Date", () => {
  assert.equal(formatDate("not a date"), "—");
});

test("a moment is the day and the time in Cairo", () => {
  const written = formatMoment("2026-12-22T22:40:00Z");
  assert.match(written, /23/);
  assert.match(written, /12:40/);
  assert.doesNotMatch(written, /[٠-٩]/);
  assert.equal(formatMoment(""), "—");
});

test("a day of a film's original is the day in Cairo, without its year", () => {
  assert.equal(formatDay("2027-01-23"), "23 يناير");
  assert.equal(formatDay("2027-07-01"), "1 يوليو");
  assert.equal(formatDay("2027-01-22T22:30:00Z"), "23 يناير");
  assert.equal(formatDay(""), "—");
});
