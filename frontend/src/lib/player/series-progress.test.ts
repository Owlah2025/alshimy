import assert from "node:assert/strict";
import { test } from "node:test";
import type { Listened } from "./listening-store";
import { seriesProgress } from "./series-progress";

const lessons = [1, 2, 3, 5].map((number) => ({ id: `lesson-${number}`, number }));
const listened = (change: Partial<Listened>): Listened => ({ s: "series", p: 0, d: 2000, done: false, at: 1, ...change });

test("a device that heard nothing starts at the first public lesson", () => {
  assert.deepEqual(seriesProgress(lessons, {}), { heard: 0, total: 4, next: 1, begun: false });
  assert.equal(seriesProgress([], {}), null);
});

test("the next lesson is the first one not heard, also when a later one was", () => {
  const heard = listened({ done: true });
  assert.deepEqual(seriesProgress(lessons, { "lesson-1": heard, "lesson-2": heard }), { heard: 2, total: 4, next: 3, begun: true });
  assert.deepEqual(seriesProgress(lessons, { "lesson-2": heard, "lesson-5": heard }), { heard: 2, total: 4, next: 1, begun: true });
});

test("a first lesson that was begun is gone on with", () => {
  assert.deepEqual(seriesProgress(lessons, { "lesson-1": listened({ p: 760 }) }), { heard: 0, total: 4, next: 1, begun: true });
  assert.equal(seriesProgress(lessons, { "lesson-1": listened({ p: 0 }) })?.begun, false);
});

test("a first lesson that was only watched is gone on with too", () => {
  assert.deepEqual(seriesProgress(lessons, { "lesson-1": listened({ v: 760, w: 2000, film: true }) }), { heard: 0, total: 4, next: 1, begun: true });
});

test("a lesson that is not public any more is not counted", () => {
  const heard = listened({ done: true });
  assert.equal(seriesProgress(lessons, { "lesson-1": heard, "lesson-4": heard })?.heard, 1);
});

test("after the last lesson the series starts over", () => {
  const all = Object.fromEntries(lessons.map(({ id }) => [id, listened({ done: true })]));
  assert.deepEqual(seriesProgress(lessons, all), { heard: 4, total: 4, next: 1, begun: false });
});
