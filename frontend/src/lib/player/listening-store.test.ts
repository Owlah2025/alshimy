import assert from "node:assert/strict";
import { test } from "node:test";
import {
  ACCOUNT_LISTENING_KEY,
  createListeningStore,
  isStarted,
  LISTENING_KEY,
  offeredPosition,
  opensOnSound,
  PLAYER_KEY,
  QUALITY_KEY,
  SPEED_KEY,
  type Account,
  type Listened,
  type Place,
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

/** Spec 007, FR-013 to FR-015: a second box while a student is signed in. */
function signedIn(start: Record<string, string> = {}, mark: string | null = "1") {
  const { values, store: visitor } = memory(start);
  const account = { mark: () => state.mark, check: () => state.mine };
  const state = { mark, mine: true };
  const storage = {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
    removeItem: (key: string) => void values.delete(key),
  };
  return { values, state, visitor, store: createListeningStore(() => storage, account satisfies Account) };
}

const oldBox = (lessons: Record<string, Partial<Listened>>) => ({
  [LISTENING_KEY]: JSON.stringify(Object.fromEntries(Object.entries(lessons).map(([id, lesson]) => [id, { s: null, p: 0, d: 1000, done: false, at: 1000, ...lesson }]))),
});

const place = (item: string, rest: Partial<Place> = {}): Place => ({
  item, series: "series-1", sound: null, film: null, last: "sound", heard: false, at: "2026-01-01T10:00:00Z", ...rest,
});

test("a student writes into the box of the account, and signed out the visitor's own is there again", () => {
  const { values, state, store } = signedIn(oldBox({ mine: { p: 100 } }));
  const before = values.get(LISTENING_KEY);
  store.keep(lesson, 760, 2535, 5000);
  assert.equal(store.all()[lesson.id].p, 760);
  assert.equal(values.get(LISTENING_KEY), before);
  // What identity/account-mark.ts does.
  values.delete(ACCOUNT_LISTENING_KEY);
  state.mark = null;
  assert.deepEqual(Object.keys(store.all()), ["mine"]);
  store.keep(lesson, 20, 2535, 6000);
  assert.deepEqual([store.all()[lesson.id].p, values.has(ACCOUNT_LISTENING_KEY)], [20, false]);
  assert.deepEqual(store.unsent().changes, [], "a visitor without an account sends nothing");
  assert.ok(!values.get(LISTENING_KEY)!.includes('"u"'));
});

test("what the page gets has the shape of 005, without a word about sending", () => {
  const { store } = signedIn();
  store.keep(film, 750, 2400, 5000);
  assert.deepEqual(store.all(), { [lesson.id]: { s: "series-1", p: 0, d: 0, v: 750, w: 2400, film: true, done: false, at: 5000 } });
  assert.equal(store.all(), store.all());
});

test("the sound and the film are sent apart, each with its own time, and once", () => {
  const { store } = signedIn();
  store.keep(lesson, 300, 2535, 1000);
  store.keep(film, 750, 2400, 4000);
  const batch = store.unsent(200, 6000);
  assert.deepEqual(batch.changes, [{ item: lesson.id, sound: { sec: 300, duration: 2535, ago: 5 }, film: { sec: 750, duration: 2400, ago: 2 }, heard: null }]);
  // The sound went on while this was on its way.
  store.keep(lesson, 305, 2535, 7000);
  store.told(batch, 7000);
  assert.deepEqual(store.unsent(200, 8000).changes, [{ item: lesson.id, sound: { sec: 305, duration: 2535, ago: 1 }, film: null, heard: null }]);
  store.told(store.unsent());
  assert.deepEqual([store.unsent().changes, store.waiting()], [[], null]);
  assert.equal(store.all()[lesson.id].p, 305, "it stays on the device");
});

// The server knows a moment only as "so long before this call came in". Of two changes a few milliseconds apart, in a call
// that came in slowly and the next one, the later would count as the older and be refused.
test("what changed while a call was on its way is newer than anything in it, also for the server", () => {
  const { store } = signedIn();
  store.keep(lesson, 600, 2535, 1000);
  store.keep(film, 100, 2400, 1000);
  const batch = store.unsent(200, 1009);
  store.keep(lesson, 1200, 2535, 1010);
  store.keep({ id: "other", seriesID: null }, 50, 1000, 1011);
  store.told(batch, 1800);
  const later = (now: number) => Object.fromEntries(store.unsent(200, now).changes.map(({ item, sound, film }) => [item, [sound?.sec, sound?.ago, film]]));
  assert.deepEqual(later(5000), { [lesson.id]: [1200, 3.2, null], other: [50, 3.989, null] }, "a lesson that the call was not about keeps its moment");

  // Also in the same millisecond.
  const same = signedIn().store;
  same.keep(lesson, 600, 2535, 1000);
  const said = same.unsent(200, 1000);
  same.keep(lesson, 1200, 2535, 1000);
  same.told(said, 1000);
  assert.equal(same.unsent(200, 1001).changes[0]?.sound?.sec, 1200);

  // Without an answer nobody knows whether it came in. What it said stays as old as it was, what is newer stays newer.
  const lost = store.unsent(200, 5000);
  store.mark(lesson, true, 2535, 5100);
  store.missed(lost, 6000);
  const { sound, heard } = store.unsent(200, 7000).changes.find(({ item }) => item === lesson.id)!;
  assert.deepEqual([sound?.ago, heard?.ago], [5.2, 1]);
  // A clock that was put back meanwhile takes nothing away.
  store.missed(lost, 10);
  assert.equal(store.unsent(200, 7000).changes.find(({ item }) => item === lesson.id)!.heard?.ago, 1);
});

test("a mark is sent only when it changed", () => {
  const { store } = signedIn();
  store.keep(lesson, 940, 1000, 1000);
  assert.deepEqual([store.unsent(200, 1000).changes[0].heard, store.waiting()], [null, "place"]);
  store.keep(lesson, 960, 1000, 2000);
  assert.deepEqual([store.unsent(200, 3000).changes[0].heard, store.waiting()], [{ value: true, ago: 1 }, "mark"]);
  store.told(store.unsent());
  // Heard once more: the mark stands already.
  store.keep(lesson, 20, 1000, 4000);
  store.keep(lesson, 970, 1000, 5000);
  assert.equal(store.unsent(200, 5000).changes[0].heard, null);
  store.told(store.unsent());

  store.mark({ id: "by-hand", seriesID: null }, true, 1000, 6000);
  assert.deepEqual(store.unsent(200, 6000).changes, [{ item: "by-hand", sound: null, film: null, heard: { value: true, ago: 0 } }], "a lesson that is only marked has no place");
});

test("a mark that was taken back takes the places along that were not sent yet", () => {
  const { store } = signedIn();
  store.keep(lesson, 300, 2535, 1000);
  store.keep(film, 750, 2400, 2000);
  store.mark(lesson, true, 2535, 3000);
  store.mark(lesson, false, 2535, 4000);
  assert.deepEqual(store.unsent(200, 5000).changes, [{ item: lesson.id, sound: null, film: null, heard: { value: false, ago: 1 } }]);
  store.keep(lesson, 40, 2535, 5000);
  assert.deepEqual(store.unsent(200, 5000).changes[0], { item: lesson.id, sound: { sec: 40, duration: 2535, ago: 0 }, film: null, heard: { value: false, ago: 1 } });
});

test("no clock matters: only the time between is sent, and a clock that was put back says now", () => {
  const { store } = signedIn();
  const tomorrow = Date.parse("2027-01-02T00:00:00Z");
  store.keep(lesson, 300, 2535, tomorrow);
  assert.equal(store.unsent(200, tomorrow + 7_250).changes[0].sound?.ago, 7.25);
  assert.equal(store.unsent(200, tomorrow - 86_400_000).changes[0].sound?.ago, 0);
});

// Q4 and research R7: signing in adds what the device had, and nothing of it can be newer than it is.
test("signing in takes the old box along, with its one time where it belongs", () => {
  const { store } = signedIn(
    oldBox({
      heardHere: { p: 300 },
      both: { p: 300, v: 750, w: 900, film: true },
      bothHeard: { p: 300, v: 750, w: 900 },
      done: { p: 960, v: 750, w: 900, film: true, done: true },
      marked: { p: 0, done: true },
      hardly: { p: 9, v: 0, w: 900 },
      takenBack: { p: 0 },
    }),
  );
  const changes = Object.fromEntries(store.unsent(200, 11_000).changes.map(({ item, ...change }) => [item, change]));
  const at = (sec: number, duration: number, ago: number | null) => ({ sec, duration, ago });
  assert.deepEqual(changes, {
    heardHere: { sound: at(300, 1000, 10), film: null, heard: null },
    both: { sound: at(300, 1000, null), film: at(750, 900, 10), heard: null },
    bothHeard: { sound: at(300, 1000, 10), film: at(750, 900, null), heard: null },
    done: { sound: at(960, 1000, null), film: at(750, 900, null), heard: { value: true, ago: 10 } },
    marked: { sound: null, film: null, heard: { value: true, ago: 10 } },
  });
  assert.equal(store.all().heardHere.p, 300, "it is offered before the account has answered");
});

test("the old box is taken along once, and an entry from before films is about the sound", () => {
  const { values, store, state } = signedIn(oldBox({ old: { p: 760, d: 2535 } }));
  store.told(store.unsent());
  assert.deepEqual([store.unsent().changes, store.all().old.p], [[], 760]);
  store.fill([]);
  assert.deepEqual([store.all(), store.unsent().changes], [{}, []]);
  // Signed out and in again.
  values.delete(ACCOUNT_LISTENING_KEY);
  state.mark = "2";
  assert.equal(store.unsent().changes.length, 1);
});

test("what the account knows is given out as if this device had heard it", () => {
  const { store } = signedIn();
  const at = Date.parse("2026-01-01T10:00:00Z");
  store.fill([
    place("sound", { sound: { sec: 300, duration: 2535 } }),
    place("film", { sound: { sec: 300, duration: 2535 }, film: { sec: 750, duration: 2400 }, last: "film" }),
    place("both", { series: null, sound: { sec: 300, duration: 2535 }, film: { sec: 750, duration: 2400 }, heard: true }),
    place("marked", { heard: true }),
    place("cleared", { sound: { sec: 0, duration: 0 }, film: { sec: 0, duration: 0 } }),
  ]);
  assert.deepEqual(store.all(), {
    sound: { s: "series-1", p: 300, d: 2535, done: false, at },
    film: { s: "series-1", p: 300, d: 2535, v: 750, w: 2400, film: true, done: false, at },
    both: { s: null, p: 300, d: 2535, v: 750, w: 2400, done: true, at },
    marked: { s: "series-1", p: 0, d: 0, done: true, at },
    cleared: { s: "series-1", p: 0, d: 0, done: false, at },
  });
  assert.deepEqual(store.unsent().changes, []);
});

test("fetching keeps what was not sent yet, also after a reload, and takes the rest from the account", () => {
  const { values, store } = signedIn();
  store.fill([place("gone", { heard: true }), place(lesson.id, { heard: true })]);
  store.keep(film, 750, 2400, 5000);
  store.keep({ id: "new", seriesID: "series-2" }, 60, 100, 6000);
  const reloaded = signedIn(Object.fromEntries(values)).store;
  reloaded.fill([place(lesson.id, { at: new Date(4000).toISOString(), series: "moved", sound: { sec: 400, duration: 2535 }, film: { sec: 10, duration: 2400 } })]);
  assert.deepEqual(reloaded.all(), {
    [lesson.id]: { s: "moved", p: 400, d: 2535, v: 750, w: 2400, film: true, done: false, at: 5000 },
    new: { s: "series-2", p: 60, d: 100, done: false, at: 6000 },
  });
  assert.deepEqual(
    reloaded.unsent(200, 6000).changes.map(({ item, sound, film: watched, heard }) => [item, sound?.sec, watched?.sec, heard]),
    [["new", 60, undefined, null], [lesson.id, undefined, 750, null]],
  );
});

test("the times of the account stand in the clock of the device", () => {
  const { store } = signedIn();
  // This device is an hour behind.
  store.fill([place(lesson.id, { heard: true })], -3_600_000);
  assert.equal(store.all()[lesson.id].at, Date.parse("2026-01-01T09:00:00Z"));
});

test("the account's box keeps 2,000 lessons, and none that was not sent is dropped", () => {
  const { store } = signedIn();
  store.keep({ id: "old", seriesID: null }, 60, 100, 1);
  store.fill(Array.from({ length: 2000 }, (_, index) => place(`lesson-${index}`, { at: new Date(1_000_000 + index).toISOString() })));
  const kept = Object.keys(store.all());
  assert.deepEqual([kept.length, kept.includes("old"), kept.includes("lesson-0"), kept.includes("lesson-1")], [2000, true, false, true]);
});

test("one call carries 200 lessons, and the rest stays for the next", () => {
  const { store } = signedIn(oldBox(Object.fromEntries(Array.from({ length: 450 }, (_, index) => [`lesson-${index}`, { p: 60 }]))));
  const sizes = [];
  for (let batch = store.unsent(); batch.changes.length > 0; batch = store.unsent()) {
    sizes.push(batch.changes.length);
    store.told(batch);
  }
  assert.deepEqual(sizes, [200, 200, 50]);
});

// FR-015: a tab that was forgotten writes neither into the old box nor into the next student's.
test("a tab whose account is gone writes nothing at all", () => {
  const { values, state, store } = signedIn({ ...oldBox({ mine: { p: 100 } }), [PLAYER_KEY]: '{"id":"of the next one"}' });
  state.mine = false;
  const before = [...values];
  store.keep(lesson, 760, 2535);
  store.mark(lesson, true, 2535);
  store.hold(lesson.id);
  store.hold(null);
  store.forget("mine");
  store.fill([place("another")]);
  store.told({ changes: [], moments: {} });
  assert.deepEqual([...values], before);
});

test("a broken word about sending drops only itself", () => {
  const good = { s: null, p: 60, d: 2535, done: false, at: 1 };
  const box = { a: { ...good, u: { a: 1 } }, b: { ...good, u: { a: "1" } }, c: { ...good, u: 7 }, d: { ...good, u: {} } };
  const { store } = signedIn({ [ACCOUNT_LISTENING_KEY]: JSON.stringify(box) });
  assert.deepEqual([Object.keys(store.all()), store.unsent().changes.map(({ item }) => item)], [["a", "b", "c", "d"], ["a"]]);
});
