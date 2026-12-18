import assert from "node:assert/strict";
import test from "node:test";
import { DISPLAY_TIME_ZONE, formatAccessEnd, formatTimestamp } from "./datetime";
import { formatLearningAccessEnd, formatLearningExpiry } from "./learning";

const INSTANT = "2026-08-27T19:25:00Z";

test("an Arabic date is written in Western digits, like every other figure in the Arabic UI", () => {
  // The Product Owner's V3 P1 direction: Arabic UI copy uses Western digits. `Intl` defaults Arabic
  // to Arabic-Indic digits, so a date beside a Western-digit count would mix the two on one card.
  // Asserting on the digits themselves rather than the whole string keeps this independent of how
  // ICU chooses to order the parts.
  const text = formatTimestamp(INSTANT, "ar");
  assert.ok(text !== null);
  assert.match(text, /[0-9]/, "an Arabic timestamp lost its Western digits");
  assert.doesNotMatch(text, /[٠-٩۰-۹]/, "Arabic-Indic digits survived in an Arabic timestamp");
  assert.match(text, /[\u0600-\u06FF]/, "an Arabic timestamp lost its Arabic words");
});

test("an English date is written in Latin digits", () => {
  const text = formatTimestamp(INSTANT, "en");
  assert.ok(text !== null);
  assert.match(text, /[0-9]/);
});

test("every rendered instant is in the platform's display timezone", () => {
  // Kuwait is UTC+3 and observes no daylight saving, so 19:25Z is 22:25 local on this date. The
  // point is that the answer does not depend on where the reader's machine happens to be — a price
  // history an Administrator reconciles against an audit log has to name one clock.
  const text = formatTimestamp(INSTANT, "en");
  assert.ok(text !== null);
  assert.match(text, /10:25/, `expected Kuwait local time in "${text}"`);
  assert.equal(DISPLAY_TIME_ZONE, "Asia/Kuwait");
});

test("an unparseable instant is refused rather than rendered as Invalid Date", () => {
  assert.equal(formatTimestamp("not-a-date", "en"), null);
});

test("the learning expiry keeps the exact text the shared formatter produces", () => {
  // `formatLearningExpiry` now delegates. If the two ever disagree, a Student's access-expiry date
  // and an Administrator's audit row are describing the same instant differently again.
  const expiry = formatLearningExpiry(INSTANT, "ar");
  assert.ok(expiry !== null);
  assert.equal(expiry.text, formatTimestamp(INSTANT, "ar"));
  assert.equal(expiry.dateTime, INSTANT);
});

test("an access end set for a day is written as that day, not as midnight of the next", () => {
  // The server stores access set for 30 June (Kuwait) as 1 July 00:00 Kuwait = 30 June 21:00 UTC.
  const boundary = "2027-06-30T21:00:00Z";
  const en = formatAccessEnd(boundary, "en")!;
  const ar = formatAccessEnd(boundary, "ar")!;
  assert.match(en, /30/);
  assert.match(en, /Jun/);
  assert.doesNotMatch(en, /Jul|12:00|AM/);
  // Arabic writes the medium date numerically: 30/06/2027, never 01/07/2027 or a time.
  assert.match(ar, /30\D+06\D+2027/);
  assert.doesNotMatch(ar, /07\D+2027|12:00|ص/);
  // Western digits in Arabic, like every other date.
  assert.doesNotMatch(ar, /[٠-٩]/);
});

test("an access end that is not a day boundary keeps its date and time", () => {
  for (const value of ["2027-06-30T09:30:00Z", "2027-06-30T21:00:00.001Z", "2027-06-30T21:00:01Z"]) {
    assert.equal(formatAccessEnd(value, "en"), formatTimestamp(value, "en"), value);
    assert.equal(formatAccessEnd(value, "ar"), formatTimestamp(value, "ar"), value);
  }
  assert.equal(formatAccessEnd("not a date", "en"), null);
});

test("the learning access end keeps the original value for the machine-readable attribute", () => {
  const formatted = formatLearningAccessEnd("2027-06-30T21:00:00Z", "en")!;
  assert.equal(formatted.dateTime, "2027-06-30T21:00:00Z");
  assert.doesNotMatch(formatted.text, /Jul/);
  assert.equal(formatLearningAccessEnd(null, "en"), null);
});
