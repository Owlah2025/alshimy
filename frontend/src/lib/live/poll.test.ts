import assert from "node:assert/strict";
import { mock, test } from "node:test";
import { pollWhileVisible } from "./poll";

const EVERY = 30_000;

/** A page whose visibility the test changes, and an API whose answers it gives by hand. */
function setUp(first = EVERY) {
  let listener = () => {};
  const page = {
    visibilityState: "visible" as DocumentVisibilityState,
    addEventListener: (_: string, added: unknown) => {
      listener = added as () => void;
    },
    removeEventListener: () => {
      listener = () => {};
    },
  };
  const questions: ((answer: string | undefined) => void)[] = [];
  const seen: string[] = [];
  const stop = pollWhileVisible(
    EVERY,
    first,
    () => new Promise<string | undefined>((resolve) => questions.push(resolve)),
    (answer) => seen.push(answer),
    page as unknown as Document,
  );
  return {
    questions,
    seen,
    stop,
    turnTo: (state: DocumentVisibilityState) => {
      page.visibilityState = state;
      listener();
    },
    answer: async (index: number, answer: string | undefined) => {
      questions[index](answer);
      await Promise.resolve();
      await Promise.resolve();
    },
  };
}

test("a visible page asks every 30 seconds, and not before", (t) => {
  mock.timers.enable({ apis: ["setTimeout"] });
  t.after(() => mock.timers.reset());
  const { questions, stop } = setUp();
  mock.timers.tick(EVERY - 1);
  assert.equal(questions.length, 0);
  mock.timers.tick(1);
  assert.equal(questions.length, 1);
  // A question that nobody answers does not hold the next one back.
  mock.timers.tick(EVERY);
  assert.equal(questions.length, 2);
  stop();
  mock.timers.tick(EVERY * 3);
  assert.equal(questions.length, 2);
});

test("a page whose answer is old asks at once", (t) => {
  mock.timers.enable({ apis: ["setTimeout"] });
  t.after(() => mock.timers.reset());
  const { questions, stop } = setUp(0);
  mock.timers.tick(1);
  assert.equal(questions.length, 1);
  mock.timers.tick(EVERY);
  assert.equal(questions.length, 2);
  stop();
});

test("a hidden page asks nothing, and at once when it is looked at again", (t) => {
  mock.timers.enable({ apis: ["setTimeout"] });
  t.after(() => mock.timers.reset());
  const { questions, turnTo, stop } = setUp();
  turnTo("hidden");
  mock.timers.tick(EVERY * 10);
  assert.equal(questions.length, 0);
  turnTo("visible");
  assert.equal(questions.length, 1);
  mock.timers.tick(EVERY);
  assert.equal(questions.length, 2);
  stop();
});

test("no answer, an overtaken one and one after the end change nothing", async (t) => {
  mock.timers.enable({ apis: ["setTimeout"] });
  t.after(() => mock.timers.reset());
  const { seen, turnTo, answer, stop } = setUp();
  turnTo("visible");
  await answer(0, "live");
  turnTo("visible");
  await answer(1, undefined);
  assert.deepEqual(seen, ["live"]);
  turnTo("visible");
  turnTo("visible");
  await answer(3, "newer");
  await answer(2, "older");
  assert.deepEqual(seen, ["live", "newer"]);
  turnTo("visible");
  stop();
  await answer(4, "late");
  assert.deepEqual(seen, ["live", "newer"]);
});
