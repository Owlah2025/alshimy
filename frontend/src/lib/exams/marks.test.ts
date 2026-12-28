import assert from "node:assert/strict";
import { test } from "node:test";
import type { WholeAttempt } from "../api/admin-attempts";
import type { ExamQuestion } from "../api/admin-exams";
import { ProblemError } from "../api/problem";
import { MarkKeeper, marksOf, sumOf, type Mark, type MarksView } from "./marks";

const essay = (id: string, points = 5): ExamQuestion => ({ id, kind: "essay", text: "سؤال تجريبي", points, max_length: 1500, notes: null });

const waiting = (marks: Record<string, Partial<Mark>> = {}): WholeAttempt => ({
  id: "attempt",
  version: 1,
  student: { id: "student", name: "طالب تجريبي أول" },
  series: { id: "series", title: "سلسلة تجريبية" },
  number: 1,
  attempts: 3,
  state: "waiting",
  started_at: "2026-12-28T08:00:00Z",
  submitted_at: "2026-12-28T08:20:00Z",
  submitted_by: "student",
  auto: { points: 4, of: 5 },
  points: null,
  percent: null,
  passed: null,
  total: 15,
  graded_by: null,
  reopened: false,
  own: false,
  notice: null,
  pass_pct: 60,
  graded_at: null,
  questions: [
    { question: { id: "c", kind: "choice", text: "سؤال تجريبي", options: [], right: null, explanation: null }, mine: null, points: null, comment: null },
    ...["a", "b"].map((id) => ({ question: essay(id), mine: "إجابة", points: marks[id]?.points ?? null, comment: marks[id]?.comment ?? null })),
  ],
});

type Meets = "lost" | "stored, answer lost" | "refused" | "slow";

/** A server with one attempt, another admin, and a clock that the test moves. */
function desk(from = waiting()) {
  const server = { whole: from };
  const plan: Meets[] = [];
  const calls: string[] = [];
  const timers = new Map<number, { at: number; run: () => void }>();
  let now = 0;
  let next = 0;
  let view: MarksView | null = null;
  let go = () => undefined as void;
  const overtaken: WholeAttempt[] = [];
  const change = (over: Partial<WholeAttempt>) => (server.whole = { ...server.whole, ...over, version: server.whole.version + 1 });
  const give = (question: string, mark: Mark) =>
    change({ questions: server.whole.questions.map((one) => (one.question.id === question ? { ...one, points: mark.points, comment: mark.comment.trim() || null } : one)) });
  const releaseNow = (points: number, by: string) => change({ state: "graded", points, percent: 80, passed: true, graded_by: by });

  async function meet(call: string, version: number, work: () => WholeAttempt) {
    calls.push(call);
    const meets = plan.shift();
    if (meets === "lost") throw new TypeError("no network");
    if (meets === "refused") throw problem(422, "VALIDATION_FAILED");
    if (meets === "slow") await new Promise<void>((resolve) => (go = resolve));
    if (version !== server.whole.version) throw problem(409, "EDIT_CONFLICT");
    const whole = work();
    if (meets === "stored, answer lost") throw new TypeError("no network");
    return whole;
  }
  const keeper = new MarkKeeper(from, {
    score: (version, question, mark) => meet(`${question}: ${mark.points} ${mark.comment}`.trim(), version, () => give(question, mark)),
    release: (version, total) =>
      meet(`release ${total}`, version, () => {
        if (total !== sumOf(server.whole, marksOf(server.whole)).points) throw problem(409, "TOTAL_CHANGED");
        return releaseNow(total, "أدمن");
      }),
    async read() {
      calls.push("read");
      if (plan.at(0) === "lost") {
        plan.shift();
        throw new TypeError("no network");
      }
      return server.whole;
    },
    after(ms, run) {
      const id = (next += 1);
      timers.set(id, { at: now + ms, run });
      return () => void timers.delete(id);
    },
    onView: (seen) => (view = seen),
    onOvertaken: (whole) => overtaken.push(whole),
  });
  return {
    server,
    keeper,
    plan,
    calls,
    overtaken,
    give,
    releaseNow,
    go: () => go(),
    view: () => view ?? keeper.current(),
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
  for (let i = 0; i < 40; i += 1) await Promise.resolve();
};
const problem = (status: number, code: string) => new ProblemError({ type: "", title: "", status, code });

test("the bar counts like the server: cut down, and passed from the first point that is enough", () => {
  const says = (a: number | null, b: number | null) => sumOf(waiting(), { a: { points: a, comment: "" }, b: { points: b, comment: "" } });
  assert.deepEqual(says(null, null), { ready: false, points: 4, percent: 26, passed: false });
  assert.deepEqual(says(5, null), { ready: false, points: 9, percent: 60, passed: true });
  assert.deepEqual(says(0, 4), { ready: true, points: 8, percent: 53, passed: false });
  assert.deepEqual(says(4, 5), { ready: true, points: 13, percent: 86, passed: true });
  // Nothing that the server could count.
  assert.equal(sumOf({ auto: null, total: 10, pass_pct: 50 }, { a: { points: 5, comment: "" } }).passed, true);
});

test("a mark is saved a moment after the press, a comment after the last letter, and only what changed", async () => {
  const { keeper, pass, calls, view, server } = desk();
  keeper.change("a", { points: 3 }, 400);
  assert.equal(view().states.a, "waiting");
  await pass(300);
  keeper.change("a", { points: 4 }, 400);
  await pass(400);
  assert.deepEqual(calls, ["a: 4"]);
  assert.deepEqual([view().states.a, view().states.b], ["saved", undefined]);
  keeper.change("b", { comment: "راجع" }, 1_500);
  await pass(1_000);
  keeper.change("b", { comment: "راجع الدرس " }, 1_500);
  await pass(1_500);
  assert.deepEqual(calls, ["a: 4", "b: null راجع الدرس"]);
  assert.equal(server.whole.version, 3);
  // The field keeps the space that is still typed after.
  assert.equal(view().marks.b.comment, "راجع الدرس ");
  keeper.change("b", { comment: "راجع الدرس" }, 1_500);
  await pass(1_500);
  assert.equal(calls.length, 2);
});

test("marks go one after the other, with what was pressed meanwhile", async () => {
  const { keeper, pass, plan, go, calls, view } = desk();
  plan.push("slow");
  keeper.change("a", { points: 1 }, 400);
  await pass(400);
  keeper.change("a", { points: 2 }, 400);
  keeper.change("b", { points: 5 }, 400);
  await pass(400);
  assert.deepEqual(calls, ["a: 1"]);
  go();
  await settled();
  assert.deepEqual(calls, ["a: 1", "a: 2", "b: 5"]);
  assert.deepEqual(view().states, { a: "saved", b: "saved" });
});

test("without a connection it says so and tries again by itself", async () => {
  const { keeper, pass, plan, calls, view, overtaken } = desk();
  plan.push("lost");
  keeper.change("a", { points: 3 }, 400);
  await pass(400);
  assert.equal(view().states.a, "failed");
  // Changed before the next try: only the last mark goes.
  keeper.change("a", { points: 5 }, 400);
  await pass(400);
  assert.deepEqual(calls, ["a: 3", "read", "a: 5"]);
  assert.equal(view().states.a, "saved");
  assert.equal(overtaken.length, 0);
});

test("a mark that arrived without an answer is no other admin's, also when the next look fails", async () => {
  const { keeper, pass, plan, calls, view, overtaken, server } = desk();
  plan.push("stored, answer lost", "lost");
  keeper.change("a", { points: 3 }, 400);
  await pass(400);
  keeper.change("a", { points: 4 }, 400);
  await pass(400);
  assert.equal(view().states.a, "failed");
  await pass(10_000);
  assert.deepEqual(calls, ["a: 3", "read", "read", "a: 4"]);
  assert.deepEqual([view().marks.a.points, server.whole.questions[1].points, overtaken.length], [4, 4, 0]);
});

test("what the server refuses stays in the field, is not sent again as it is, and holds the release back", async () => {
  const { keeper, pass, plan, calls, view } = desk();
  plan.push("refused");
  keeper.change("a", { points: 3, comment: "طويل" }, 400);
  await pass(400);
  assert.equal(view().states.a, "refused");
  assert.ok(view().error instanceof ProblemError);
  keeper.change("b", { points: 2 }, 400);
  await pass(400);
  assert.equal(await keeper.release(9), false);
  assert.deepEqual(calls, ["a: 3 طويل", "b: 2"]);
  keeper.change("a", { comment: "" }, 400);
  assert.equal(await keeper.release(9), true);
});

test("another admin changed it: theirs is shown, and what waits here stays where they changed nothing", async () => {
  const { keeper, pass, give, view, overtaken, server } = desk();
  keeper.change("a", { points: 2, comment: "تعليق" }, 1_500);
  give("a", { points: 5, comment: "" });
  give("b", { points: 1, comment: "منه" });
  await pass(1_500);
  assert.equal(overtaken.length, 1);
  assert.deepEqual(view().marks, { a: { points: 5, comment: "تعليق" }, b: { points: 1, comment: "منه" } });
  assert.deepEqual(marksOf(server.whole).a, { points: 5, comment: "تعليق" });
  assert.equal(view().states.a, "saved");
});

test("another admin released it: their result is shown and nothing is sent any more", async () => {
  const { keeper, pass, releaseNow, view, overtaken, calls } = desk(waiting({ a: { points: 5 }, b: { points: 5 } }));
  releaseNow(14, "أدمن تاني");
  keeper.change("a", { points: 1 }, 400);
  await pass(400);
  assert.deepEqual([overtaken.length, view().whole.graded_by, view().marks.a.points], [1, "أدمن تاني", 5]);
  await pass(60_000);
  assert.deepEqual(calls, ["a: 1", "read"]);
});

test("the release saves first and takes exactly the total of the page", async () => {
  const { keeper, calls, view, server } = desk(waiting({ a: { points: 5 } }));
  keeper.change("b", { points: 4 }, 400);
  assert.equal(await keeper.release(13), true);
  assert.deepEqual(calls, ["b: 4", "release 13"]);
  assert.deepEqual([view().whole.state, server.whole.points], ["graded", 13]);
});

test("a total that is another one by now is not released", async () => {
  const { keeper, give, view, overtaken, server } = desk(waiting({ a: { points: 5 }, b: { points: 5 } }));
  give("b", { points: 0, comment: "" });
  assert.equal(await keeper.release(14), false);
  assert.deepEqual([server.whole.state, overtaken.length, view().marks.b.points], ["waiting", 1, 0]);
});

test("a release whose answer got lost is out once, and is this admin's", async () => {
  const both = waiting({ a: { points: 5 }, b: { points: 5 } });
  const seen = desk(both);
  seen.plan.push("stored, answer lost");
  assert.equal(await seen.keeper.release(14), true);
  assert.equal(seen.overtaken.length, 0);

  const blind = desk(both);
  blind.plan.push("stored, answer lost", "lost");
  await assert.rejects(blind.keeper.release(14), TypeError);
  assert.equal(await blind.keeper.release(14), true);
  assert.deepEqual([blind.calls, blind.overtaken.length], [["release 14", "read", "read"], 0]);

  const never = desk(both);
  never.plan.push("lost");
  await assert.rejects(never.keeper.release(14), TypeError);
  assert.equal(await never.keeper.release(14), true);
  assert.deepEqual(never.calls, ["release 14", "read", "release 14"]);
});

test("an old copy of the page takes what is there now, unless somebody began to write", async () => {
  const fresh = desk();
  fresh.give("a", { points: 5, comment: "" });
  await fresh.keeper.refresh();
  assert.equal(fresh.view().marks.a.points, 5);
  const touched = desk();
  touched.keeper.change("b", { comment: "تعليق" }, 1_500);
  touched.give("a", { points: 5, comment: "" });
  await touched.keeper.refresh();
  assert.equal(touched.view().marks.b.comment, "تعليق");
  assert.equal(touched.view().whole.version, 1);
});
