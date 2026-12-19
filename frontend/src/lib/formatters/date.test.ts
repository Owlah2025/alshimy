import assert from "node:assert/strict";
import { test } from "node:test";
import { formatDate } from "./date";

test("a date is written in Arabic with Western digits", () => {
  const written = formatDate("2026-12-18T09:00:00Z");
  assert.match(written, /2026/);
  assert.doesNotMatch(written, /[٠-٩]/);
});

test("an unreadable value is a dash, not Invalid Date", () => {
  assert.equal(formatDate("not a date"), "—");
});
