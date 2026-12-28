import assert from "node:assert/strict";
import { test } from "node:test";
import { questionsApi, type AnswerInput } from "../api/admin-questions";
import { ProblemError } from "../api/problem";
import { DraftSaver, emptyAnswer, sameAnswer, whenLeft, type DraftState, type StoredDraft } from "./draft";

/** A server with one question, and a clock that the test moves. */
function desk(from: Partial<StoredDraft> = {}) {
  const server = { version: 1, answer: emptyAnswer, status: "in_progress", ...from };
  const timers = new Map<number, { at: number; run: () => void }>();
  let now = 0;
  let next = 0;
  const calls: { kind: string; answer?: AnswerInput; version?: number }[] = [];
  const states: DraftState[] = [];
  /** What the next requests meet. */
  const plan: ("lost" | "stored, answer lost" | "conflict" | "over" | "refused" | "slow")[] = [];
  let release = () => undefined as void;

  const saver = new DraftSaver(
    { version: server.version, answer: server.answer },
    {
      async save(answer, version) {
        calls.push({ kind: "save", answer, version });
        const meets = plan.shift();
        if (meets === "lost") throw new TypeError("no network");
        if (meets === "refused") throw problem(422, "VALIDATION_FAILED");
        if (meets === "over") throw problem(409, "UNSUPPORTED_STATE_TRANSITION");
        if (meets === "conflict" || version !== server.version) throw problem(409, "EDIT_CONFLICT");
        if (meets === "slow") await new Promise<void>((resolve) => (release = resolve));
        server.version += 1;
        server.answer = answer;
        if (meets === "stored, answer lost") throw new TypeError("no network");
        return { version: server.version, answer };
      },
      async read() {
        calls.push({ kind: "read" });
        return { version: server.version, answer: server.answer };
      },
      after(ms, run) {
        const id = (next += 1);
        timers.set(id, { at: now + ms, run });
        return () => void timers.delete(id);
      },
      onState: (state) => states.push(state),
    },
  );
  return {
    server,
    saver,
    calls,
    states,
    plan,
    release: () => release(),
    saves: () => calls.filter(({ kind }) => kind === "save"),
    async pass(ms: number) {
      now += ms;
      for (const [id, { at, run }] of [...timers]) {
        if (at > now) continue;
        timers.delete(id);
        run();
      }
      await settled();
    },
  };
}

const settled = async () => {
  for (let i = 0; i < 20; i += 1) await Promise.resolve();
};
const problem = (status: number, code: string) => new ProblemError({ type: "", title: "", status, code } as ConstructorParameters<typeof ProblemError>[0]);
const written = (text: string): AnswerInput => ({ ...emptyAnswer, text });

test("two seconds after the last change it is saved, once", async () => {
  const { saver, pass, saves, states, server } = desk();
  saver.change(written("أول"));
  await pass(1_900);
  saver.change(written("أول رد"));
  await pass(1_900);
  assert.equal(saves().length, 0);
  await pass(100);
  assert.deepEqual(saves(), [{ kind: "save", answer: written("أول رد"), version: 1 }]);
  assert.equal(server.answer.text, "أول رد");
  assert.deepEqual(states, ["waiting", "saving", "saved"]);
  await pass(60_000);
  assert.equal(saves().length, 1);
});

test("looking at a question saves nothing, and neither does writing something and taking it away again", async () => {
  const { saver, pass, saves } = desk({ answer: written("كان هنا") });
  saver.flush();
  await pass(10_000);
  saver.change(written("كان هنا ثم"));
  saver.change(written("كان هنا"));
  await pass(10_000);
  saver.flush();
  await settled();
  assert.equal(saves().length, 0);
});

test("a hidden page saves at once", async () => {
  const { saver, saves, pass } = desk();
  saver.change(written("نص"));
  saver.flush();
  await settled();
  assert.deepEqual(saves(), [{ kind: "save", answer: written("نص"), version: 1 }]);
  await pass(10_000);
  assert.equal(saves().length, 1);
});

test("what is written while it saves is saved after it, with the new version", async () => {
  const { saver, pass, saves, plan, release, server } = desk();
  plan.push("slow");
  saver.change(written("أول"));
  await pass(2_000);
  saver.change(written("تاني"));
  await pass(2_000);
  assert.equal(saves().length, 1);
  release();
  await settled();
  await pass(2_000);
  assert.deepEqual(saves().map(({ answer, version }) => [answer?.text, version]), [
    ["أول", 1],
    ["تاني", 2],
  ]);
  assert.equal(server.answer.text, "تاني");
});

test("a page that is hidden while it saves sends what was written meanwhile right after it", async () => {
  const { saver, pass, saves, plan, release, states } = desk();
  plan.push("slow");
  saver.change(written("أول"));
  await pass(2_000);
  saver.change(written("تاني"));
  saver.flush();
  await settled();
  assert.equal(saves().length, 1);
  release();
  await settled();
  assert.deepEqual(saves().map(({ answer, version }) => [answer?.text, version]), [
    ["أول", 1],
    ["تاني", 2],
  ]);
  assert.equal(states.at(-1), "saved");
  await pass(60_000);
  assert.equal(saves().length, 2);
});

test("a page that is about to close saves before the browser stops waiting for it", () => {
  const page = new EventTarget();
  const shown = Object.assign(new EventTarget(), { visibilityState: "visible" });
  let saved = 0;
  const stop = whenLeft(page, shown, () => (saved += 1));
  const closing = new Event("beforeunload", { cancelable: true });
  page.dispatchEvent(closing);
  assert.equal(saved, 1);
  assert.equal(closing.defaultPrevented, false, "nobody is asked whether to leave");
  page.dispatchEvent(new Event("pagehide"));
  assert.equal(saved, 2);

  shown.dispatchEvent(new Event("visibilitychange"));
  assert.equal(saved, 2, "the page is shown again");
  shown.visibilityState = "hidden";
  shown.dispatchEvent(new Event("visibilitychange"));
  assert.equal(saved, 3);

  stop();
  for (const name of ["beforeunload", "pagehide"]) page.dispatchEvent(new Event(name));
  shown.dispatchEvent(new Event("visibilitychange"));
  assert.equal(saved, 3);
});

test("every saving of a draft outlives its page, also one that began before the page was closed", async () => {
  const originalFetch = globalThis.fetch;
  const drafts: (RequestInit | undefined)[] = [];
  globalThis.fetch = async (input, init) => {
    if (init?.method === "PUT") drafts.push(init);
    return new Response(JSON.stringify({ csrf_token: "csrf" }), { status: 200, headers: { "Content-Type": "application/json" } });
  };
  try {
    await questionsApi.saveDraft("q", 3, written("نص"));
  } finally {
    globalThis.fetch = originalFetch;
  }
  assert.deepEqual(drafts.map((init) => init?.keepalive), [true]);
});

test("without a network the text stays, and it is tried again", async () => {
  const { saver, pass, saves, plan, states, server } = desk();
  plan.push("lost", "lost");
  saver.change(written("نص"));
  await pass(2_000);
  assert.equal(states.at(-1), "failed");
  await pass(10_000);
  assert.equal(states.at(-1), "failed");
  await pass(10_000);
  assert.equal(states.at(-1), "saved");
  assert.equal(server.answer.text, "نص");
  assert.equal(saves().length, 3);
});

test("a save whose answer was lost is no conflict with itself", async () => {
  const { saver, pass, plan, states, server } = desk();
  plan.push("stored, answer lost");
  saver.change(written("نص"));
  await pass(2_000);
  assert.equal(states.at(-1), "failed");
  saver.change(written("نص أطول"));
  await pass(2_000);
  assert.equal(states.at(-1), "saved");
  assert.deepEqual([server.version, server.answer.text], [3, "نص أطول"]);
});

test("another admin's change stops the saving, and the text stays here", async () => {
  const { saver, pass, saves, server, states } = desk();
  server.version = 5;
  server.answer = written("نص مشرف تاني");
  saver.change(written("نصي"));
  await pass(2_000);
  assert.equal(states.at(-1), "conflict");
  saver.change(written("نصي أنا"));
  saver.flush();
  await pass(60_000);
  assert.equal(saves().length, 1);
  assert.equal(server.answer.text, "نص مشرف تاني");

  // After looking at theirs, one's own can take its place, or be thrown away.
  saver.take({ version: 5, answer: server.answer });
  saver.change(written("نصي أنا"));
  await pass(2_000);
  assert.deepEqual([server.version, server.answer.text], [6, "نصي أنا"]);
});

test("a lost answer and another admin's change after it are a conflict", async () => {
  const { saver, pass, plan, server, states } = desk();
  plan.push("lost");
  saver.change(written("نصي"));
  await pass(2_000);
  server.version = 2;
  server.answer = written("نص مشرف تاني");
  await pass(10_000);
  assert.equal(states.at(-1), "conflict");
  assert.equal(server.answer.text, "نص مشرف تاني");
});

test("a question that was answered or closed meanwhile takes no draft", async () => {
  const { saver, pass, saves, plan, states } = desk();
  plan.push("over");
  saver.change(written("نص"));
  await pass(2_000);
  assert.equal(states.at(-1), "conflict");
  await pass(60_000);
  assert.equal(saves().length, 1);
});

test("what the server refuses waits for the next change", async () => {
  const { saver, pass, saves, plan, states } = desk();
  plan.push("refused");
  saver.change(written("طويل"));
  await pass(2_000);
  assert.equal(states.at(-1), "refused");
  await pass(60_000);
  assert.equal(saves().length, 1);
  saver.change(written("أقصر"));
  await pass(2_000);
  assert.equal(states.at(-1), "saved");
});

test("after «إرسال الرد» no draft is saved any more, also not one whose two seconds were running", async () => {
  const { saver, pass, saves, calls } = desk();
  saver.change(written("نص"));
  await pass(1_000);
  await saver.finish(async (version) => {
    calls.push({ kind: "send", version });
    return { version: version + 1, answer: written("نص") };
  });
  saver.change(written("نص بعد الإرسال"));
  saver.flush();
  await pass(60_000);
  assert.equal(saves().length, 0);
  assert.deepEqual(calls, [{ kind: "send", version: 1 }]);
});

test("sending waits for a save that is on its way, and has its version", async () => {
  const { saver, pass, plan, release, calls } = desk();
  plan.push("slow");
  saver.change(written("نص"));
  await pass(2_000);
  saver.change(written("نص كامل"));
  const sent = saver.finish(async (version) => {
    calls.push({ kind: "send", version });
    return { version: version + 1, answer: written("نص كامل") };
  });
  await settled();
  assert.deepEqual(calls.map(({ kind }) => kind), ["save"]);
  release();
  await sent;
  assert.deepEqual(calls.map(({ kind, version }) => [kind, version]), [
    ["save", 1],
    ["send", 2],
  ]);
});

test("a sending that failed goes on saving", async () => {
  const { saver, pass, server } = desk();
  saver.change(written("نص"));
  await assert.rejects(saver.finish(async () => Promise.reject(new TypeError("no network"))));
  await pass(2_000);
  assert.equal(server.answer.text, "نص");
});

test("another change of the question, as its علم, goes in turn and leaves the draft alone", async () => {
  const { saver, pass, server, saves } = desk();
  saver.change(written("نص"));
  await saver.inTurn(async (version) => {
    server.version = version + 1;
    return { version: version + 1, answer: emptyAnswer };
  });
  await pass(2_000);
  assert.deepEqual(saves().map(({ version }) => version), [2]);
  assert.equal(server.answer.text, "نص");
});

test("an answer is the same when nothing that is sent differs", () => {
  const answer: AnswerInput = { text: "نص", voice_id: null, item_id: "l", item_at_sec: 60, visibility: "private" };
  assert.equal(sameAnswer(answer, { ...answer }), true);
  for (const other of [{ text: "نص آخر" }, { voice_id: "v" }, { item_id: "m" }, { item_at_sec: null }, { visibility: "publishable" as const }]) {
    assert.equal(sameAnswer(answer, { ...answer, ...other }), false, JSON.stringify(other));
  }
  // The server cuts what nobody sees.
  assert.equal(sameAnswer(answer, { ...answer, text: "نص \n" }), true);
  // Only a choice about nothing is no draft: the server would throw it away.
  assert.equal(sameAnswer(emptyAnswer, { ...emptyAnswer, visibility: "publishable" }), true);
});
