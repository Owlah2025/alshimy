import assert from "node:assert/strict";
import test from "node:test";

import { ProblemError, type ApiProblem } from "../api/problem";
import { strings } from "../strings";
import { adminMessage, fieldMessages, seriesInTheWay } from "./messages";

function refused(code: string, more: Partial<ApiProblem> = {}, retryAfter: number | null = null): ProblemError {
  return new ProblemError({ type: "about:blank", title: code, status: 503, code, ...more }, retryAfter);
}

test("each answer about YouTube has its own sentence", () => {
  for (const code of [
    "PLAYLIST_NOT_AVAILABLE",
    "PLAYLIST_EMPTY",
    "PLAYLIST_ALREADY_IMPORTED",
    "YOUTUBE_NOT_CONNECTED",
    "YOUTUBE_UNAVAILABLE",
    "RATE_LIMITED",
  ] as const) {
    assert.equal(adminMessage(refused(code)), strings.content.errors[code]);
  }
  assert.equal(adminMessage(refused("PLAYLIST_TOO_LONG", { count: 1240 })), "القائمة فيها 1240 فيديو، والحد 1000.");
  assert.equal(adminMessage(refused("MISSING_CHANGED", { count: 14 })), "العدد زاد وبقى 14. راجعهم تاني.");
});

test("the daily limit names the hour in Cairo when YouTube counts again", () => {
  const now = new Date("2026-12-23T07:30:00Z");
  assert.equal(
    adminMessage(refused("YOUTUBE_LIMIT_REACHED", {}, 30 * 60), now),
    "وصلنا للحد اليومي ليوتيوب. جرّب بعد الساعة 10:00 ص.",
  );
});

test("a refused link is said under its field, and a series in the way is named", () => {
  const error = refused("VALIDATION_FAILED", { status: 422, errors: [{ code: "PERSONAL_PLAYLIST", pointer: "#/url" }] });
  assert.equal(fieldMessages(error).url, strings.content.fields.PERSONAL_PLAYLIST);
  assert.equal(seriesInTheWay(refused("PLAYLIST_ALREADY_IMPORTED", { series_id: "s-1" })), "s-1");
  assert.equal(seriesInTheWay(new Error("offline")), undefined);
});
