import assert from "node:assert/strict";
import { test } from "node:test";
import { createListeningStore, LISTENING_KEY, offeredPosition, PLAYER_KEY, SPEED_KEY, type Listened } from "./listening-store";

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
