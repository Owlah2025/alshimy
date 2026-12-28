import assert from "node:assert/strict";
import { test } from "node:test";
import { ProblemError } from "../api/problem";
import { askUntilAnswered } from "./ask-again";

const refusal = (status: number, retryAfter: number | null = null) => new ProblemError({ type: "about:blank", title: "", status, code: "X" }, retryAfter);

/** Asks a server that answers with these, one after the other. */
function asking(answers: (Error | string)[], signal = new AbortController().signal) {
  const waited: number[] = [];
  const answer = askUntilAnswered(
    async () => {
      const next = answers.shift()!;
      if (next instanceof Error) throw next;
      return next;
    },
    signal,
    async (seconds) => void waited.push(seconds),
  );
  return { waited, answer };
}

test("a page that opens asks until there is an answer", async () => {
  const { waited, answer } = asking([new TypeError(), refusal(503), refusal(500), refusal(429, 30), new TypeError(), new TypeError(), "the paper"]);
  assert.equal(await answer, "the paper");
  assert.deepEqual(waited, [1, 2, 4, 30, 8, 8]);
});

test("a refusal is an answer", async () => {
  for (const status of [401, 403, 404, 409, 422]) {
    const { waited, answer } = asking([refusal(status), "never"]);
    await assert.rejects(answer, (error) => error instanceof ProblemError && error.problem.status === status);
    assert.deepEqual(waited, []);
  }
});

test("nobody asks for a page that was left", async () => {
  const left = new AbortController();
  left.abort();
  await assert.rejects(asking([new TypeError(), "never"], left.signal).answer, { name: "AbortError" });
});
