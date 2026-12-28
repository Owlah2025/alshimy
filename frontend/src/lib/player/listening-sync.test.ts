import assert from "node:assert/strict";
import { test } from "node:test";
import { ProblemError } from "../api/problem";
import { BATCH, createListeningStore, type Change, type Place } from "./listening-store";
import { createListeningSync } from "./listening-sync";

const lesson = { id: "lesson-3", seriesID: "series-1" };
const refusal = (status: number, retryAfter: number | null = null) =>
  new ProblemError({ type: "about:blank", title: "", status, code: "X" }, retryAfter);

/** One page with a clock that only this test moves, and a server that answers when it is told to. */
function page({ box = {} as Record<string, string>, mark = "1" as string | null } = {}) {
  const values = new Map(Object.entries(box));
  const storage = {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
    removeItem: (key: string) => void values.delete(key),
  };
  const state = { mark, now: 1_000_000, signedOut: 0, renewed: 0, ready: (): Promise<void> | null => null };
  let began = mark;
  const account = {
    mark: () => state.mark,
    check() {
      const same = began === state.mark || began === null;
      began = state.mark;
      return same;
    },
  };
  const timers = new Map<number, { at: number; run: () => void }>();
  const calls: { kind: "send" | "read"; at: number; changes: Change[]; answer: (value?: Place[] | Error) => void }[] = [];
  const ask = <T,>(kind: "send" | "read", changes: Change[]) =>
    new Promise<T>((resolve, reject) => {
      calls.push({ kind, at: state.now, changes, answer: (value) => (value instanceof Error ? reject(value) : resolve((value ?? []) as T)) });
    });
  const store = createListeningStore(() => storage, account);
  let next = 0;
  const sync = createListeningSync({
    store,
    account,
    ready: () => state.ready(),
    send: (changes) => ask<void>("send", changes),
    read: () => ask<Place[]>("read", []),
    renew: async () => void (state.renewed += 1),
    signedOut() {
      state.signedOut += 1;
      state.mark = null;
    },
    now: () => state.now,
    later(ms, run) {
      const id = (next += 1);
      timers.set(id, { at: state.now + ms, run });
      return () => timers.delete(id);
    },
  });
  /** Lets everything that waits for an answer go on. */
  const settle = () => new Promise<void>((done) => setImmediate(done));
  async function pass(seconds: number) {
    const until = state.now + seconds * 1000;
    for (;;) {
      const due = [...timers].filter(([, { at }]) => at <= until).sort(([, a], [, b]) => a.at - b.at)[0];
      if (!due) break;
      timers.delete(due[0]);
      state.now = Math.max(state.now, due[1].at);
      due[1].run();
      await settle();
    }
    state.now = until;
    await settle();
  }
  async function answer(value?: Place[] | Error) {
    calls.at(-1)!.answer(value);
    await settle();
  }
  const kinds = () => calls.map(({ kind }) => kind);
  return { values, state, store, sync, calls, timers, pass, answer, kinds, settle };
}

const listened = (values: Map<string, string>) => values.get("alshimy.listening.account.v1") ?? "";

test("a visitor without an account sends nothing, whatever happens", async () => {
  const { store, sync, calls, timers, pass, settle } = page({ mark: null });
  sync.start();
  store.keep(lesson, 60, 1000, 1);
  store.mark(lesson, true, 1000, 2);
  sync.soon();
  sync.away();
  await pass(3600);
  sync.look();
  await sync.finish();
  await settle();
  assert.deepEqual([calls.length, timers.size], [0, 0]);
});

test("a visit begins with fetching, after what is left from the last one", async () => {
  const { store, sync, calls, answer, kinds, state } = page();
  store.keep(lesson, 60, 1000, state.now - 90_000);
  sync.start();
  await answer();
  assert.deepEqual([kinds(), calls[0].changes[0].sound?.ago], [["send", "read"], 90]);
  await answer([{ item: "other", series: null, sound: { sec: 30, duration: 60 }, film: null, last: "sound", heard: false, at: "2026-01-01T00:00:00Z" }]);
  assert.deepEqual(Object.keys(store.all()), ["other"], "the account has the last word when nothing waits");
  assert.equal(calls.length, 2);
});

test("whoever shows what the account knows learns when all of this device has come there", async () => {
  const { store, sync, answer, pass, state, calls } = page();
  let told = 0;
  const off = sync.onSent(() => (told += 1));
  for (let number = 0; number <= BATCH; number += 1) store.mark({ id: `lesson-${number}`, seriesID: "series-1" }, true, 1000, state.now);
  sync.start();
  await answer(refusal(500));
  assert.equal(told, 0, "nothing arrived");
  await pass(20);
  await answer();
  assert.equal(told, 0, "the second part is on its way");
  await answer();
  assert.deepEqual([told, store.waiting(), calls.at(-1)!.kind], [1, null, "read"]);
  await answer();
  assert.equal(told, 1, "a fetch is no news from here");
  off();
  store.mark(lesson, true, 1000, state.now);
  assert.equal(told, 1);
});

test("while a lesson plays its place goes every 15 seconds, one call at a time", async () => {
  const { store, sync, calls, answer, pass, state, kinds } = page();
  sync.start();
  await answer();
  for (let second = 0; second < 60; second += 5) {
    store.keep(lesson, 60 + second, 1000, state.now);
    await pass(0);
    if (kinds().at(-1) === "send") await answer();
    await pass(5);
  }
  assert.deepEqual(calls.slice(1).map(({ at }) => (at - calls[1].at) / 1000), [0, 15, 30, 45, 60]);
  await answer();

  // One that takes long is not joined by a second.
  store.keep(lesson, 200, 1000, state.now);
  await pass(20);
  const waiting = calls.length;
  store.keep(lesson, 300, 1000, state.now);
  store.mark(lesson, true, 1000, state.now);
  sync.soon();
  sync.away();
  await pass(60);
  assert.equal(calls.length, waiting);
  await answer();
  await pass(5);
  assert.equal(calls.length, waiting + 1);
  assert.deepEqual([calls.at(-1)!.changes[0].sound?.sec, calls.at(-1)!.changes[0].heard?.value], [300, true]);
});

test("a pause and a mark go at once, and never more than 12 times a minute", async () => {
  const { store, sync, calls, answer, pass, state } = page();
  sync.start();
  await answer();
  const from = state.now;
  store.keep(lesson, 60, 1000, state.now);
  sync.soon();
  await pass(0);
  assert.equal(calls.length, 2);
  await answer();
  for (let index = 0; index < 120; index += 1) {
    const before = calls.length;
    store.mark({ id: `lesson-${index % 7}`, seriesID: null }, index % 2 === 0, 1000, state.now);
    await pass(0.5);
    if (calls.length > before) await answer();
  }
  const inAMinute = calls.filter(({ kind, at }) => kind === "send" && at < from + 60_000).length;
  assert.ok(inAMinute <= 12 && inAMinute >= 11, `${inAMinute} calls in a minute`);
});

test("the page goes away: what waits goes at once, and only that", async () => {
  const { store, sync, calls, answer, pass, state } = page();
  sync.start();
  await answer();
  store.keep(lesson, 60, 1000, state.now);
  await pass(0);
  await answer();
  store.keep(lesson, 63, 1000, state.now);
  sync.away();
  await pass(0);
  assert.equal(calls.at(-1)!.changes[0].sound?.sec, 63);
  await answer();
  const sent = calls.length;
  sync.away();
  // It plays on behind a locked screen: every 15 seconds again, not at every step.
  for (const second of [5, 10]) {
    store.keep(lesson, 63 + second, 1000, state.now);
    await pass(5);
  }
  assert.equal(calls.length, sent);
});

test("the next page and coming back fetch again, when the last answer is older than 30 seconds", async () => {
  const { sync, answer, pass, kinds, state } = page();
  sync.start();
  await answer();
  await pass(30);
  sync.look();
  await pass(0);
  assert.deepEqual(kinds(), ["read"]);
  await pass(1);
  sync.look();
  sync.look();
  await pass(0);
  assert.deepEqual(kinds(), ["read", "read"]);
  await answer(refusal(503));
  // It was not answered: the next try comes by itself, and a page in between does not hurry it.
  sync.look();
  await pass(14);
  assert.equal(kinds().length, 2);
  await pass(1);
  await answer();
  assert.equal(kinds().length, 3);
  state.mark = null;
  await pass(3600);
  sync.look();
  await pass(0);
  assert.equal(kinds().length, 3);
});

test("a big old box goes in three calls, and then the account is asked", async () => {
  const old = Object.fromEntries(Array.from({ length: 450 }, (_, index) => [`lesson-${index}`, { s: null, p: 60, d: 100, done: false, at: 1 }]));
  const { sync, calls, answer, kinds } = page({ box: { "alshimy.listening.v1": JSON.stringify(old) } });
  sync.start();
  for (let call = 0; call < 3; call += 1) await answer();
  assert.deepEqual([kinds(), calls.map(({ changes }) => changes.length)], [["send", "send", "send", "read"], [200, 200, 50, 0]]);
});

test("nobody signed in for the server: the box goes, and nothing more is sent", async () => {
  for (const during of ["read", "send"]) {
    const { store, sync, calls, answer, pass, state } = page();
    sync.start();
    if (during === "send") {
      await answer();
      store.keep(lesson, 60, 1000, state.now);
      await pass(0);
    }
    const before = calls.length;
    await answer(refusal(401));
    assert.equal(state.signedOut, 1);
    store.keep(lesson, 70, 1000, state.now);
    sync.soon();
    await pass(600);
    assert.equal(calls.length, before);
  }
});

test("an answer for an account that is gone changes nothing", async () => {
  const { values, store, sync, state, answer, pass } = page();
  sync.start();
  await answer();
  store.keep(lesson, 60, 1000, state.now);
  await pass(0);
  // Meanwhile another student signs in, in another tab.
  values.set("alshimy.listening.account.v1", "{}");
  state.mark = "2";
  await answer(refusal(401));
  assert.deepEqual([state.signedOut, listened(values)], [0, "{}"]);

  const other = page();
  other.sync.start();
  other.state.mark = "2";
  await other.answer([{ item: "x", series: null, sound: null, film: null, last: "sound", heard: true, at: "2026-01-01T00:00:00Z" }]);
  assert.equal(listened(other.values), "");
});

test("too many calls wait as long as the server says, and an API that is away is asked ever more rarely", async () => {
  const { store, sync, calls, answer, pass, state } = page();
  sync.start();
  await answer();
  store.keep(lesson, 60, 1000, state.now);
  await pass(0);
  await answer(refusal(429, 42));
  sync.soon();
  await pass(41);
  assert.equal(calls.length, 2);
  await pass(1);
  assert.equal(calls.length, 3);

  const times = [];
  for (let round = 0; round < 7; round += 1) {
    const at = state.now;
    await answer(round % 2 ? refusal(503) : new TypeError("Failed to fetch"));
    const before = calls.length;
    while (calls.length === before) await pass(1);
    times.push(Math.round((state.now - at) / 1000));
  }
  assert.deepEqual(times, [15, 30, 60, 120, 240, 240, 240]);
  await answer();
  assert.equal(store.waiting(), null, "nothing was lost");
});

test("a place that moved while the last one was on its way is the newer one for the server", async () => {
  const { store, sync, calls, answer, pass, state } = page();
  sync.start();
  await answer();
  store.keep(lesson, 600, 2535, state.now);
  sync.soon();
  await pass(0);
  store.keep(lesson, 1200, 2535, state.now);
  sync.soon();
  state.now += 700;
  await answer();
  await pass(5);
  const [first, second] = calls.slice(1);
  assert.deepEqual([first.changes[0].sound?.sec, second.changes[0].sound?.sec], [600, 1200]);
  // At most as old as the first answer: the server cannot have the first one later than that.
  assert.ok(second.at - second.changes[0].sound!.ago! * 1000 >= first.at + 700);
});

test("the moments are counted back from the call itself, not from before its form token was fetched", async () => {
  const { store, sync, calls, answer, pass, settle, state } = page();
  let come = () => {};
  state.ready = () => new Promise<void>((done) => (come = done));
  sync.start();
  await answer();
  store.keep(lesson, 600, 2535, state.now);
  sync.soon();
  await pass(3);
  assert.equal(calls.length, 1, "it waits for the token");
  store.keep(lesson, 603, 2535, state.now);
  await pass(2);
  come();
  await settle();
  assert.deepEqual([calls[1].changes[0].sound?.sec, calls[1].changes[0].sound?.ago], [603, 2]);

  // Somebody signs out while the token is on its way: nothing goes to the next one.
  await answer();
  store.keep(lesson, 700, 2535, state.now);
  sync.soon();
  await pass(5);
  state.mark = null;
  come();
  await settle();
  assert.equal(calls.length, 2);
});

test("a token that does not come is a call that did not work", async () => {
  const { store, sync, calls, answer, pass, settle, state } = page();
  sync.start();
  await answer();
  let asked = 0;
  state.ready = async () => {
    asked += 1;
    if (asked < 3) throw refusal(asked === 1 ? 404 : 500);
  };
  store.keep(lesson, 600, 2535, state.now);
  sync.soon();
  await pass(0);
  await settle();
  assert.deepEqual([asked, calls.length], [1, 1], "a refusal of the token drops nothing and is not asked again at once");
  await pass(600);
  assert.deepEqual([asked, calls.length, calls.at(-1)!.changes[0].sound?.sec], [3, 2, 600]);

  const gone = page();
  gone.sync.start();
  await gone.answer();
  gone.state.ready = async () => {
    throw refusal(401);
  };
  gone.store.keep(lesson, 600, 2535, gone.state.now);
  gone.sync.soon();
  await gone.pass(0);
  assert.deepEqual([gone.state.signedOut, gone.calls.length], [1, 1]);
});

test("an old form token is read again, once, and the changes are taken from the box anew", async () => {
  const { store, sync, calls, answer, pass, state } = page();
  sync.start();
  await answer();
  store.keep(lesson, 60, 1000, state.now);
  await pass(0);
  store.keep(lesson, 65, 1000, state.now);
  await answer(refusal(403));
  assert.deepEqual([state.renewed, calls.length, calls.at(-1)!.changes[0].sound?.sec], [1, 3, 65]);
  await answer(refusal(403));
  await pass(14);
  assert.deepEqual([state.renewed, calls.length], [1, 3]);
});

test("what the server cannot take does not stand in the way of the rest", async () => {
  for (const status of [400, 404, 422]) {
    const { store, sync, answer, pass, state } = page();
    sync.start();
    await answer();
    store.keep(lesson, 60, 1000, state.now);
    await pass(0);
    await answer(refusal(status));
    assert.deepEqual([store.waiting(), store.all()[lesson.id].p], [null, 60]);
  }
});

test("signing out sends the rest first, also when a call is on its way", async () => {
  const { store, sync, calls, answer, pass, state, settle } = page();
  sync.start();
  await answer();
  store.keep(lesson, 60, 1000, state.now);
  await pass(0);
  store.mark(lesson, true, 1000, state.now);
  let done = false;
  void sync.finish().then(() => (done = true));
  await settle();
  assert.equal(done, false);
  await answer();
  assert.deepEqual([done, calls.at(-1)!.changes[0].heard?.value], [false, true]);
  await answer();
  assert.equal(done, true);
  // A failure ends it too.
  store.keep(lesson, 90, 1000, state.now);
  const last = sync.finish();
  await settle();
  await answer(new TypeError("Failed to fetch"));
  await last;
});

test("a tab that is told of another account asks for that one's places", async () => {
  const { sync, state, answer, pass, kinds } = page();
  sync.start();
  await answer();
  state.mark = "2";
  sync.start();
  await pass(0);
  assert.deepEqual(kinds(), ["read", "read"]);
});
