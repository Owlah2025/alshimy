import assert from "node:assert/strict";
import { test } from "node:test";
import {
  createListeningStore,
  isStarted,
  LISTENING_KEY,
  offeredPosition,
  opensOnSound,
  PLAYER_KEY,
  QUALITY_KEY,
  SPEED_KEY,
  type Listened,
} from "./listening-store";

function memory(start: Record<string, string> = {}) {
  const values = new Map(Object.entries(start));
  const storage = {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
    removeItem: (key: string) => void values.delete(key),
  };
  return { values, store: createListeningStore(() => storage) };
}

const lesson = { id: "lesson-3", seriesID: "series-1" };

test("a place is written and read back, by a new visit too", () => {
  const { values, store } = memory();
  store.keep(lesson, 760.8, 2535, 1000);
  assert.deepEqual(store.all()[lesson.id], { s: "series-1", p: 760, d: 2535, done: false, at: 1000 });
  const later = memory({ [LISTENING_KEY]: values.get(LISTENING_KEY)! }).store;
  assert.equal(offeredPosition(later.all()[lesson.id]), 760);
});

test("the same answer is the same object until something changes", () => {
  const { store } = memory();
  assert.equal(store.all(), store.all());
  store.keep(lesson, 60, 2535);
  const once = store.all();
  assert.equal(store.all(), once);
  store.keep(lesson, 65, 2535);
  assert.notEqual(store.all(), once);
});

test("a lesson that was hardly begun leaves no trace", () => {
  const { values, store } = memory();
  store.keep(lesson, 9, 2535);
  assert.equal(values.has(LISTENING_KEY), false);
  store.keep(lesson, 10, 2535);
  store.keep(lesson, 0, 2535);
  assert.equal(store.all()[lesson.id].p, 0);
});

test("500 lessons are remembered, and the oldest go first", () => {
  const { store } = memory();
  for (let index = 0; index < 502; index += 1) store.keep({ id: `lesson-${index}`, seriesID: null }, 60, 2535, 1000 + index);
  const kept = Object.keys(store.all());
  assert.equal(kept.length, 500);
  assert.ok(!kept.includes("lesson-0") && !kept.includes("lesson-1") && kept.includes("lesson-2"));
});

test("a broken record is dropped, alone", () => {
  const good: Listened = { s: null, p: 60, d: 2535, done: false, at: 1 };
  const broken = { a: null, b: 5, c: { ...good, p: "60" }, d: { ...good, d: -1 }, e: { ...good, done: 1 }, f: { p: 60 } };
  const { store } = memory({ [LISTENING_KEY]: JSON.stringify({ good, ...broken }) });
  assert.deepEqual(store.all(), { good });
  for (const text of ["", "{", "[]", "7", "null"]) assert.deepEqual(memory({ [LISTENING_KEY]: text }).store.all(), {});
});

test("a storage that throws only forgets", () => {
  const refused = () => {
    throw new Error("SecurityError");
  };
  for (const store of [createListeningStore(refused), createListeningStore(() => ({ getItem: refused, setItem: refused, removeItem: refused }))]) {
    store.keep(lesson, 60, 2535);
    store.mark(lesson, true, 2535);
    store.hold(lesson.id);
    store.keepSpeed(2);
    store.forget(lesson.id);
    assert.deepEqual([store.all(), store.held(), store.speed()], [{}, null, 1]);
  }
});

test("a lesson is heard at 95% of it, and stays heard", () => {
  const { store } = memory();
  store.keep(lesson, 949, 1000);
  assert.equal(store.all()[lesson.id].done, false);
  store.keep(lesson, 950, 1000);
  assert.equal(store.all()[lesson.id].done, true);
  store.keep(lesson, 20, 1000);
  assert.equal(store.all()[lesson.id].done, true);
  // A length nobody knows makes nothing heard.
  store.keep({ id: "unmeasured", seriesID: null }, 60, null);
  assert.equal(store.all().unmeasured.done, false);
});

test("a lesson is marked by hand, and the mark taken back forgets the place", () => {
  const { store } = memory();
  store.keep(lesson, 760, 2535);
  store.mark(lesson, true, 2535);
  assert.deepEqual([store.all()[lesson.id].done, store.all()[lesson.id].p], [true, 760]);
  store.mark(lesson, false, 2535);
  assert.deepEqual([store.all()[lesson.id].done, store.all()[lesson.id].p], [false, 0]);
  store.mark({ id: "never-played", seriesID: "series-1" }, true, null);
  assert.equal(store.all()["never-played"].done, true);
});

test("a place is offered from 10 seconds to 30 seconds before the end", () => {
  const at = (p: number): Listened => ({ s: null, p, d: 1000, done: false, at: 1 });
  assert.deepEqual([9, 10, 500, 970, 971].map((p) => offeredPosition(at(p))), [null, 10, 500, 970, null]);
  assert.equal(offeredPosition(undefined), null);
});

test("what the player held and the speed are remembered, and a forgotten lesson is gone from both", () => {
  const { store } = memory();
  store.keep(lesson, 60, 2535);
  store.hold(lesson.id);
  store.keepSpeed(1.5);
  assert.deepEqual([store.held(), store.speed()], [lesson.id, 1.5]);
  store.forget("another");
  assert.equal(store.held(), lesson.id);
  store.forget(lesson.id);
  assert.deepEqual([store.held(), store.all()], [null, {}]);
  const odd = memory({ [PLAYER_KEY]: '{"id":7}', [SPEED_KEY]: "3" }).store;
  assert.deepEqual([odd.held(), odd.speed()], [null, 1]);
});

test("whoever listens is told, until they leave", () => {
  const { store } = memory();
  let told = 0;
  const leave = store.subscribe(() => (told += 1));
  store.keep(lesson, 60, 2535);
  store.announce();
  leave();
  store.keep(lesson, 65, 2535);
  assert.equal(told, 2);
});

/** The film of the lesson (spec 005, FR-027, FR-028). */
const film = { ...lesson, medium: "video" as const };

test("the film and a sound file by hand keep a place each", () => {
  const { store } = memory();
  store.keep(lesson, 300, 2535, 1000);
  store.keep(film, 750, 2400, 2000);
  const watched = store.all()[lesson.id];
  assert.deepEqual(watched, { s: "series-1", p: 300, d: 2535, v: 750, w: 2400, film: true, done: false, at: 2000 });
  assert.deepEqual([offeredPosition(watched), offeredPosition(watched, "video")], [300, 750]);
  // The other way round.
  store.keep(lesson, 310, 2535, 3000);
  const heard = store.all()[lesson.id];
  assert.deepEqual(heard, { s: "series-1", p: 310, d: 2535, v: 750, w: 2400, done: false, at: 3000 });
  assert.deepEqual([offeredPosition(heard), offeredPosition(heard, "video")], [310, 750]);
});

test("a film and its own sound are one recording: both offer what was used last, also after a new visit", () => {
  const { values, store } = memory();
  store.keep(lesson, 300, 2400);
  store.keep(film, 1800, 2400);
  const later = memory({ [LISTENING_KEY]: values.get(LISTENING_KEY)! }).store;
  for (const medium of ["audio", "video"] as const) assert.equal(offeredPosition(later.all()[lesson.id], medium, true), 1800);
  later.keep(lesson, 1900, 2400);
  for (const medium of ["audio", "video"] as const) assert.equal(offeredPosition(later.all()[lesson.id], medium, true), 1900);
});

test("an entry from before films is about the sound", () => {
  const old: Listened = { s: null, p: 760, d: 2535, done: false, at: 1 };
  const { store } = memory({ [LISTENING_KEY]: JSON.stringify({ [lesson.id]: old }) });
  const listened = store.all()[lesson.id];
  assert.deepEqual([offeredPosition(listened), offeredPosition(listened, "video"), offeredPosition(listened, "video", true)], [760, null, 760]);
  assert.equal(opensOnSound(listened, null), true);
  assert.equal(opensOnSound(listened, { soundIsFromVideo: true }), true);
});

test("a lesson opens on what was used last", () => {
  const { store } = memory();
  assert.equal(opensOnSound(undefined, { soundIsFromVideo: true }), false);
  store.keep(lesson, 300, 2535);
  store.keep(film, 750, 2400);
  for (const soundIsFromVideo of [true, false]) assert.equal(opensOnSound(store.all()[lesson.id], { soundIsFromVideo }), false);
  // The lesson went back to YouTube, which leaves no place: its sound is what there is to go on with.
  assert.equal(opensOnSound(store.all()[lesson.id], null), true);
  store.keep(lesson, 310, 2535);
  for (const soundIsFromVideo of [true, false]) assert.equal(opensOnSound(store.all()[lesson.id], { soundIsFromVideo }), true);
});

test("a lesson that was only watched is begun, and heard at 95% of the film", () => {
  const { store } = memory();
  store.keep(film, 9, 1000);
  assert.deepEqual(store.all(), {});
  store.keep(film, 40, 1000);
  assert.deepEqual([isStarted(store.all()[lesson.id]), store.all()[lesson.id].done], [true, false]);
  store.keep(film, 950, 1000);
  assert.equal(store.all()[lesson.id].done, true);
});

test("a mark keeps both places, and its taking back clears both", () => {
  const { store } = memory();
  store.keep(lesson, 300, 2535);
  store.keep(film, 750, 2400);
  store.mark(lesson, true, 2400, 5);
  assert.deepEqual(store.all()[lesson.id], { s: "series-1", p: 300, d: 2400, v: 750, w: 2400, film: true, done: true, at: 5 });
  store.mark(lesson, false, 2400, 6);
  assert.deepEqual(store.all()[lesson.id], { s: "series-1", p: 0, d: 2400, done: false, at: 6 });
  assert.equal(isStarted(store.all()[lesson.id]), false);
});

test("a broken place of a film drops the record", () => {
  const good = { s: null, p: 60, d: 2535, v: 70, w: 2400, film: true, done: false, at: 1 };
  const broken = { a: { ...good, v: "70" }, b: { ...good, w: -1 }, c: { ...good, film: false } };
  assert.deepEqual(memory({ [LISTENING_KEY]: JSON.stringify({ good, ...broken }) }).store.all(), { good });
});

test("the quality is remembered, and something else is «تلقائي»", () => {
  const { store } = memory();
  assert.equal(store.quality(), "auto");
  store.keepQuality(480);
  assert.equal(store.quality(), 480);
  store.keepQuality("auto");
  assert.equal(store.quality(), "auto");
  for (const text of ["", "x", "-480", "4.5"]) assert.equal(memory({ [QUALITY_KEY]: text }).store.quality(), "auto");
});
