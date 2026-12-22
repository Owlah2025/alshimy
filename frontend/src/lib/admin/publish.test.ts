import assert from "node:assert/strict";
import test from "node:test";

import type { PublishState } from "../api/content";
import { canMove, saveWithState } from "./publish";

type Row = { state: PublishState; version: number; title: string };

async function save(from: PublishState, to: PublishState, edits: boolean, failMove = false) {
  const steps: string[] = [];
  let held: Row = { state: from, version: 1, title: "old" };
  const run = saveWithState<Row>(
    held,
    to,
    edits
      ? async (row) => {
          steps.push(`edit@${row.version}`);
          return { ...row, title: "new", version: row.version + 1 };
        }
      : null,
    async (row, state) => {
      steps.push(`${state}@${row.version}`);
      if (failMove) throw new Error("refused");
      return { ...row, state, version: row.version + 1 };
    },
    (row) => {
      held = row;
    },
  );
  const failed = await run.then(
    () => false,
    () => true,
  );
  return { steps, held, failed };
}

test("fields are saved before publishing, and the state changes first on the way out", async () => {
  assert.deepEqual((await save("draft", "published", true)).steps, ["edit@1", "published@2"]);
  assert.deepEqual((await save("published", "hidden", true)).steps, ["hidden@1", "edit@2"]);
  assert.deepEqual((await save("published", "published", true)).steps, ["edit@1"]);
  assert.deepEqual((await save("hidden", "draft", false)).steps, ["draft@1"]);
});

test("a refused publish leaves the page holding the saved fields and their version", async () => {
  const { held, failed } = await save("draft", "published", true, true);
  assert.equal(failed, true);
  assert.deepEqual(held, { state: "draft", version: 2, title: "new" });
});

test("only the transitions of data-model.md are offered", () => {
  const states: PublishState[] = ["draft", "published", "hidden"];
  const allowed = states.flatMap((from) => states.filter((to) => canMove(from, to)).map((to) => `${from}>${to}`));
  assert.deepEqual(allowed, [
    "draft>draft",
    "draft>published",
    "published>published",
    "published>hidden",
    "hidden>draft",
    "hidden>published",
    "hidden>hidden",
  ]);
});
