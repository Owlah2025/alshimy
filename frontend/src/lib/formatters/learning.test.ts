import assert from "node:assert/strict";
import { test } from "node:test";
import {
  DEFAULT_DISPLAY_TIME_ZONE,
  formatLearningExpiry,
  formatLearningInteger,
  formatLearningPercent,
  formatLearningPositionSeconds,
} from "./learning";

test("expiry formatting preserves the authoritative instant and uses the configured timezone", () => {
  const value = "2026-12-22T20:59:59Z";
  const formatted = formatLearningExpiry(value, "en");
  assert.deepEqual(formatted, {
    dateTime: value,
    text: new Intl.DateTimeFormat("en", {
      dateStyle: "medium",
      timeStyle: "short",
      timeZone: DEFAULT_DISPLAY_TIME_ZONE,
    }).format(new Date(value)),
  });
  assert.notEqual(
    formatted?.text,
    new Intl.DateTimeFormat("en", {
      dateStyle: "medium",
      timeStyle: "short",
      timeZone: "UTC",
    }).format(new Date(value)),
  );
});

test("null and malformed expiry values never produce an invented date", () => {
  assert.equal(formatLearningExpiry(null, "ar"), null);
  assert.equal(formatLearningExpiry("not-a-date", "en"), null);
});

test("progress values are written in Western digits in both languages without changing their values", () => {
  // V3 P1 (Product Owner): Arabic UI copy uses Western digits, so a progress figure reads the same
  // as the lesson count and the date printed beside it.
  assert.equal(formatLearningInteger(4, "en"), "4");
  assert.equal(formatLearningInteger(4, "ar"), "4");
  assert.equal(formatLearningPercent(40, "en"), "40%");
  assert.equal(formatLearningPercent(40, "ar"), "40%");
  assert.match(formatLearningInteger(1234, "ar"), /^1\D?234$/);
  assert.equal(formatLearningPositionSeconds(125.5, "en"), "125.5");
  assert.doesNotMatch(formatLearningPositionSeconds(125.5, "ar"), /[٠-٩]/);
  assert.match(formatLearningPositionSeconds(125.5, "ar"), /^125.5$/);
});
