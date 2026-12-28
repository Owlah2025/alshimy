import assert from "node:assert/strict";
import { test } from "node:test";
import type { AskedQuestion, Attempt, Sheet, Stored } from "../api/attempts";
import { ProblemError } from "../api/problem";
import { createCountdown } from "./countdown";
import { createPaperStore, type PaperStore } from "./paper-store";

const refusal = (status: number, code = "X", retryAfter: number | null = null) => new ProblemError({ type: "about:blank", title: "", status, code }, retryAfter);
const noAnswer = new TypeError("fetch failed");
const submitted = (by: "student" | "deadline" = "student") => ({ state: "waiting", submitted_by: by }) as Attempt;
const running = { state: "running", remaining_ms: 500_000 } as Attempt;

const choice = (id: string): AskedQuestion => ({ id, kind: "choice", text: "سؤال تجريبي", points: 1, options: [{ id: "a", text: "اختيار 1" }, { id: "b", text: "اختيار 2" }] });
const essay = (id: string): AskedQuestion => ({ id, kind: "essay", text: "سؤال تجريبي", points: 5, max_length: 5000 });

type Call = { kind: "store" | "submit"; at: number; sheet: Sheet; away: boolean; given: Record<string, string | null>; answer: (value: Stored | Attempt | Error) => Promise<void> };

/** A page with a clock that only this test moves, and a server that answers when it is told to. */
function page({
  questions = [choice("q1"), choice("q2"), essay("q3")],
  answers = {} as Record<string, string>,
  typed = {} as Record<string, string>,
  seconds = 1200,
} = {}) {
  const state = { now: 0, wall: 1_800_000_000_000, box: undefined as Record<string, string> | null | undefined };
  const timers = new Map<number, { at: number; run: () => void }>();
  const calls: Call[] = [];
  let next = 0;
  const settle = () => new Promise<void>((done) => setImmediate(done));
  const ask = <T,>(kind: Call["kind"], sheet: Sheet, away: boolean) =>
    new Promise<T>((resolve, reject) => {
      const given = Object.fromEntries(sheet.answers.map((one) => [one.question, "essay" in one ? one.essay : one.choice]));
      calls.push({
        kind,
        at: state.now,
        sheet,
        away,
        given,
        answer(value) {
          if (value instanceof Error) reject(value);
          else resolve(value as T);
          return settle();
        },
      });
    });
  const countdown = createCountdown({ now: () => state.now, wallClock: () => state.wall });
  countdown.told(seconds * 1000, 0);
  const store = createPaperStore({
    paper: { holder: "h1", seq: 4, questions, answers },
    typed,
    send: { store: (sheet, away) => ask<Stored>("store", sheet, away), submit: (sheet) => ask<Attempt>("submit", sheet, false) },
    keep: (box) => void (state.box = box),
    countdown,
    later(ms, run) {
      const id = (next += 1);
      timers.set(id, { at: state.now + ms, run });
      return () => timers.delete(id);
    },
  });
  async function pass(seconds: number) {
    const until = state.now + seconds * 1000;
    for (;;) {
      const due = [...timers].filter(([, { at }]) => at <= until).sort(([, a], [, b]) => a.at - b.at)[0];
      if (!due) break;
      timers.delete(due[0]);
      const at = Math.max(state.now, due[1].at);
      state.wall += at - state.now;
      state.now = at;
      due[1].run();
      await settle();
    }
    state.wall += until - state.now;
    state.now = until;
    await settle();
  }
  /** The server takes the last request. */
  const taken = (left = countdown.left() ?? 0) => {
    const call = calls.at(-1)!;
    return call.answer({ seq: call.sheet.seq, remaining_ms: left });
  };
  return { state, store, calls, pass, settle, taken, timers };
}

const saved = (store: PaperStore) => store.view().saved;

test("an answer goes two seconds after it, and counts as stored only when the server says so (FR-028)", async () => {
  const { store, calls, pass, taken, state } = page();
  assert.equal(saved(store), "saved");
  store.answer("q1", "a");
  assert.equal(saved(store), "saving");
  assert.deepEqual(state.box, { q1: "a" });
  await pass(1.9);
  assert.equal(calls.length, 0);
  await pass(0.1);
  assert.deepEqual(calls[0].sheet, { holder: "h1", seq: 5, answers: [{ question: "q1", choice: "a" }] });
  assert.equal(saved(store), "saving");
  await taken();
  assert.equal(saved(store), "saved");
  assert.equal(state.box, null);
  assert.equal(calls.length, 1);
});

test("while somebody writes, the text goes when they stop, and every ten seconds anyway", async () => {
  const { store, calls, pass, taken } = page();
  for (let second = 1; second <= 12; second += 1) {
    store.answer("q3", "ن".repeat(second));
    await pass(1);
    if (calls.length === 1 && second === 10) await taken();
  }
  assert.deepEqual(calls.map(({ at }) => at), [10_000]);
  await pass(1);
  assert.deepEqual(calls.map(({ at }) => at), [10_000, 13_000]);
  assert.deepEqual(calls[1].given, { q3: "ن".repeat(12) });
});

test("another question sends at once what is not stored, and nothing when everything is", async () => {
  const { store, calls, settle, pass, taken } = page();
  store.turn();
  await pass(0);
  assert.equal(calls.length, 0);
  store.answer("q1", "b");
  store.turn();
  await pass(0);
  assert.equal(calls.length, 1);
  await taken();
  await settle();
  assert.equal(calls.length, 1);
});

test("one request at a time: what changes meanwhile goes with the next one, under a higher number", async () => {
  const { store, calls, pass, taken } = page();
  store.answer("q1", "a");
  await pass(2);
  store.answer("q1", "b");
  store.answer("q2", "a");
  store.turn();
  await pass(8);
  assert.equal(calls.length, 1);
  await taken();
  assert.equal(saved(store), "saving", "the server has the first choice, and the page the second");
  await pass(0);
  assert.equal(calls.length, 2);
  assert.equal(calls[1].sheet.seq, 6);
  assert.deepEqual(calls[1].given, { q1: "b", q2: "a" });
  await taken();
  assert.equal(saved(store), "saved");
});

test("without an answer it tries again after 1, 2, 4, 8, 8 seconds, with everything that is not confirmed", async () => {
  const { store, calls, pass, state } = page();
  store.answer("q1", "a");
  await pass(2);
  for (const pause of [1, 2, 4, 8, 8]) {
    const before = calls.length;
    await calls.at(-1)!.answer(noAnswer);
    assert.equal(saved(store), "unsaved");
    await pass(pause - 0.001);
    assert.equal(calls.length, before, `not before ${pause} seconds`);
    await pass(0.001);
    assert.equal(calls.length, before + 1, `after ${pause} seconds`);
  }
  assert.deepEqual(calls.map(({ sheet }) => sheet.seq), [5, 6, 7, 8, 9, 10]);
  assert.ok(calls.every(({ given }) => given.q1 === "a"));
  assert.deepEqual(state.box, { q1: "a" });
  await calls.at(-1)!.answer({ seq: 10, remaining_ms: 1_000_000 });
  assert.equal(saved(store), "saved");
  // The pauses begin anew.
  store.answer("q1", "b");
  await pass(2);
  await calls.at(-1)!.answer(noAnswer);
  await pass(1);
  assert.equal(calls.length, 8);
});

test("an answer that got lost may have arrived: going back to the old choice is sent too", async () => {
  const { store, calls, pass, taken } = page({ answers: { q1: "a" } });
  store.answer("q1", "b");
  await pass(2);
  await calls[0].answer(noAnswer);
  store.answer("q1", "a");
  assert.equal(saved(store), "unsaved");
  await pass(2);
  assert.deepEqual(calls[1].given, { q1: "a" });
  await taken();
  assert.equal(saved(store), "saved");
  // Without a request between, the old choice is what the server has.
  store.answer("q1", "b");
  store.answer("q1", "a");
  assert.equal(saved(store), "saved");
});

test("the server had a newer number: nothing of this request counts as stored", async () => {
  const { store, calls, pass, taken } = page();
  store.answer("q1", "a");
  await pass(2);
  await calls[0].answer({ seq: 40, remaining_ms: 1_000_000 });
  assert.equal(saved(store), "saving");
  await pass(2);
  assert.equal(calls[1].sheet.seq, 41);
  assert.deepEqual(calls[1].given, { q1: "a" });
  await taken();
  assert.equal(saved(store), "saved");
});

test("an answer that is emptied is sent as nothing", async () => {
  const { store, calls, pass } = page({ answers: { q1: "a", q3: "نص تجريبي" } });
  store.answer("q3", "");
  await pass(2);
  assert.deepEqual(calls[0].sheet.answers, [{ question: "q3", essay: null }]);
});

test("every twenty seconds it asks for the time, also when nothing changed", async () => {
  const { store, calls, pass, taken } = page();
  await pass(19.9);
  assert.equal(calls.length, 0);
  await pass(0.1);
  assert.deepEqual(calls[0].sheet, { holder: "h1", seq: 5, answers: [] });
  await taken(900_000);
  assert.equal(store.seconds(), 900);
  await pass(20);
  assert.equal(calls.length, 2);
  // Without a connection nothing is lost, so nothing is said.
  await calls[1].answer(noAnswer);
  assert.equal(saved(store), "saved");
  store.answer("q1", "a");
  assert.equal(saved(store), "unsaved");
});

test("a page that comes back to the front, a connection and a clock that jumped ask at once", async () => {
  const { store, calls, pass, taken, state } = page();
  store.look();
  await pass(0);
  assert.equal(calls.length, 0);
  store.back();
  await pass(0);
  assert.equal(calls.length, 1);
  await taken();
  state.wall += 3 * 3_600_000;
  await pass(1);
  assert.equal(calls.length, 2);
  assert.equal(store.seconds(), 1199, "the clock of the phone changes nothing that is shown");
  await calls[1].answer(noAnswer);
  store.back();
  await pass(0);
  assert.equal(calls.length, 3, "a connection does not wait for the pause");
});

test("a page that goes away sends at once, in a request that outlives it", async () => {
  const { store, calls } = page();
  store.away();
  assert.equal(calls.length, 0);
  store.answer("q3", "نص تجريبي");
  store.away();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].away, true);
});

test("too many requests: it waits as long as the server says", async () => {
  const { store, calls, pass } = page();
  store.answer("q1", "a");
  await pass(2);
  await calls[0].answer(refusal(429, "RATE_LIMITED", 25));
  store.turn();
  store.back();
  await pass(24.9);
  assert.equal(calls.length, 1);
  await pass(0.1);
  assert.equal(calls.length, 2);
});

test("a long sheet is cut: at most 30 answers, and 48 KB", async () => {
  const many = Array.from({ length: 70 }, (_, i) => choice(`q${i}`));
  const { store, calls, pass, taken } = page({ questions: many });
  many.forEach(({ id }) => store.answer(id, "a"));
  await pass(2);
  assert.equal(calls[0].sheet.answers.length, 30);
  await taken();
  await pass(0);
  assert.equal(calls[1].sheet.answers.length, 30);
  await taken();
  await pass(0);
  assert.equal(calls[2].sheet.answers.length, 10);
  await taken();
  assert.equal(saved(store), "saved");

  const essays = Array.from({ length: 12 }, (_, i) => essay(`e${i}`));
  const long = page({ questions: essays });
  essays.forEach(({ id }) => long.store.answer(id, "نص\n\"".repeat(1000)));
  await long.pass(2);
  for (let i = 0; i < 10 && saved(long.store) !== "saved"; i += 1) {
    const body = new TextEncoder().encode(JSON.stringify(long.calls.at(-1)!.sheet)).length;
    assert.ok(body <= 48 * 1024 && body > 30 * 1024, `${body} bytes`);
    await long.taken();
    await long.pass(0);
    if (long.calls.at(-1)!.sheet.answers.length < 5) break;
  }
  await long.taken();
  assert.equal(saved(long.store), "saved");
  assert.deepEqual(long.calls.flatMap(({ given }) => Object.keys(given)).sort(), essays.map(({ id }) => id).sort());
});

test("one text that the server does not take does not keep the others", async () => {
  const { store, calls, pass, taken } = page();
  store.answer("q1", "a");
  store.answer("q2", "b");
  store.answer("q3", "نص تجريبي");
  await pass(2);
  await calls[0].answer(refusal(422, "VALIDATION_FAILED"));
  for (let i = 1; i <= 3; i += 1) {
    await pass(0);
    assert.equal(calls[i].sheet.answers.length, 1);
    if (calls[i].given.q2) await calls[i].answer(refusal(422, "VALIDATION_FAILED"));
    else await taken();
  }
  await pass(5);
  assert.equal(calls.length, 4, "it is not sent again as it is");
  assert.equal(saved(store), "unsaved", "and the page does not say that it is stored");
  store.answer("q2", "a");
  await pass(2);
  assert.deepEqual(calls[4].given, { q2: "a" });
  await taken();
  assert.equal(saved(store), "saved");
});

test("after a reload the texts of this page are laid over the stored ones and sent at once", async () => {
  const { store, calls, pass, state, taken } = page({ answers: { q1: "a", q2: "a" }, typed: { q2: "b", q3: "نص تجريبي", gone: "x" } });
  assert.deepEqual({ ...store.view().answers }, { q1: "a", q2: "b", q3: "نص تجريبي" });
  assert.equal(saved(store), "saving");
  await pass(0);
  assert.deepEqual(calls[0].given, { q2: "b", q3: "نص تجريبي" });
  await taken();
  assert.equal(state.box, null);
});

test("another page has the attempt: this one stops and keeps still (FR-030)", async () => {
  const { store, calls, pass, timers } = page();
  store.answer("q1", "a");
  await pass(2);
  await calls[0].answer(refusal(409, "HELD_ELSEWHERE"));
  assert.equal(store.view().phase, "elsewhere");
  store.answer("q1", "b");
  assert.equal(store.view().answers.q1, "a");
  store.submit();
  store.back();
  await pass(60);
  assert.equal(calls.length, 1);
  assert.equal(timers.size, 0);
});

test("nobody is signed in any more, or the attempt is gone", async () => {
  for (const [status, phase] of [[401, "signed-out"], [404, "over"]] as const) {
    const { store, calls, pass, timers } = page();
    store.answer("q1", "a");
    await pass(2);
    await calls[0].answer(refusal(status));
    assert.equal(store.view().phase, phase);
    await pass(60);
    assert.equal(calls.length, 1);
    assert.equal(timers.size, 0);
  }
});

test("submitting sends what is not stored with it, and takes no more answers", async () => {
  const { store, calls, pass, state } = page();
  store.answer("q1", "a");
  store.submit();
  assert.equal(store.view().phase, "submitting");
  store.answer("q1", "b");
  await pass(0);
  assert.equal(calls[0].kind, "submit");
  assert.deepEqual(calls[0].given, { q1: "a" });
  await calls[0].answer(submitted());
  const view = store.view();
  assert.equal(view.phase, "over");
  assert.equal(view.attempt?.state, "waiting");
  assert.equal(view.dropped, false);
  assert.equal(state.box, null);
});

test("submitting waits for the request that is on its way, and is said again until it is answered", async () => {
  const { store, calls, pass, taken } = page();
  store.answer("q1", "a");
  await pass(2);
  store.answer("q2", "b");
  store.submit();
  await pass(5);
  assert.equal(calls.length, 1);
  await taken();
  await pass(0);
  assert.equal(calls[1].kind, "submit");
  assert.deepEqual(calls[1].given, { q2: "b" });
  await calls[1].answer(noAnswer);
  assert.equal(store.view().phase, "submitting");
  assert.equal(saved(store), "unsaved");
  await pass(1);
  assert.equal(calls[2].kind, "submit");
  assert.equal(calls[2].sheet.seq, 7);
  assert.deepEqual(calls[2].given, { q2: "b" });
  // The server had a newer number, so the attempt still runs.
  await calls[2].answer(running);
  await pass(1);
  assert.equal(calls[3].kind, "submit");
  await calls[3].answer(submitted());
  assert.equal(store.view().phase, "over");
});

test("a long sheet is stored in parts before it is submitted", async () => {
  const many = Array.from({ length: 40 }, (_, i) => choice(`q${i}`));
  const { store, calls, pass, taken } = page({ questions: many });
  many.forEach(({ id }) => store.answer(id, "a"));
  store.submit();
  await pass(0);
  await taken();
  await pass(0);
  assert.deepEqual(calls.map(({ kind, sheet }) => [kind, sheet.answers.length]), [["store", 30], ["submit", 10]]);
});

test("at the end the page takes no more answers and submits by itself (FR-029)", async () => {
  const { store, calls, pass } = page({ seconds: 10 });
  await pass(9);
  store.answer("q3", "نص تجريبي");
  assert.equal(store.seconds(), 1);
  await pass(1);
  assert.equal(store.seconds(), 0);
  assert.equal(store.view().phase, "ending");
  store.answer("q3", "نص آخر");
  assert.equal(calls[0].kind, "submit");
  assert.deepEqual(calls[0].given, { q3: "نص تجريبي" });
  await calls[0].answer(submitted());
  assert.equal(store.view().dropped, false);
});

test("the end without a connection: it goes on trying, and after 30 seconds says that the server did it", async () => {
  const { store, calls, pass } = page({ seconds: 10 });
  store.answer("q1", "a");
  await pass(2);
  await calls[0].answer(noAnswer);
  await pass(1);
  await calls[1].answer(noAnswer);
  await pass(2);
  await calls[2].answer(noAnswer);
  await pass(4);
  await calls[3].answer(noAnswer);
  // The end does not wait for a pause of eight seconds.
  await pass(1);
  assert.equal(store.view().phase, "ending");
  assert.equal(calls[4].kind, "submit");
  await calls[4].answer(noAnswer);
  assert.equal(store.view().late, false);
  for (let i = 0; i < 40; i += 1) {
    await pass(1);
    await calls.at(-1)!.answer(noAnswer);
  }
  assert.equal(store.view().late, true);
  assert.equal(store.view().phase, "ending");
  store.back();
  await pass(0);
  await calls.at(-1)!.answer(submitted("deadline"));
  assert.equal(store.view().phase, "over");
  assert.equal(store.view().dropped, true, "the choice never reached the server");
});

test("the server submitted it already: what was not stored is dropped, and the page knows", async () => {
  for (const [typed, dropped] of [[true, true], [false, false]]) {
    const { store, calls, pass, state } = page();
    if (typed) store.answer("q1", "a");
    await pass(20);
    await calls[0].answer(refusal(409, "SUBMITTED"));
    const view = store.view();
    assert.deepEqual([view.phase, view.attempt, view.dropped], ["over", null, dropped]);
    assert.equal(state.box, null);
  }
});

test("a page that is closed sends what is left, and touches nothing after it", async () => {
  const { store, calls, pass, state, timers } = page();
  store.answer("q1", "a");
  store.close();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].away, true);
  state.box = { of: "the page after it" };
  await calls[0].answer({ seq: 5, remaining_ms: 1 });
  await pass(60);
  assert.equal(calls.length, 1);
  assert.equal(timers.size, 0);
  assert.deepEqual(state.box, { of: "the page after it" });
});

test("the view stays the same object until something changes, and says it when it does", async () => {
  const { store, pass, taken } = page();
  const view = store.view();
  let told = 0;
  const off = store.subscribe(() => (told += 1));
  await pass(3);
  assert.equal(store.view(), view, "a second that passes is no change of the paper");
  assert.equal(told, 3);
  store.answer("q1", "a");
  assert.notEqual(store.view(), view);
  assert.equal(told, 4);
  off();
  await pass(2);
  await taken();
  assert.equal(told, 4);
});
