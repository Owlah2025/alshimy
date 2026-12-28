import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";
import type { Paper } from "../api/attempts";
import { createPaperOpener, forgetPapers, paperBox } from "./paper-box";

const kept = new Map<string, string>();
let refuses = false;
const storage = {
  get length() {
    return kept.size;
  },
  key: (at: number) => [...kept.keys()][at] ?? null,
  getItem(key: string) {
    if (refuses) throw new Error("no storage here");
    return kept.get(key) ?? null;
  },
  setItem(key: string, value: string) {
    if (refuses) throw new Error("no storage here");
    kept.set(key, value);
  },
  removeItem: (key: string) => void kept.delete(key),
};
(globalThis as { window?: unknown }).window = { sessionStorage: storage };

beforeEach(() => {
  kept.clear();
  refuses = false;
});

type Asked = { after: string | null; as: string | null };

/** The server of contracts/attempts.md, "Taking over", with one attempt. */
function server() {
  const state = { holder: null as string | null, made: 0, asked: [] as Asked[], loses: 0 };
  let ids = 0;
  const open = createPaperOpener(
    async (_id, page) => {
      state.asked.push(page);
      const continues = page.after !== null && page.as !== null && (state.holder === page.after || state.holder === page.as);
      state.holder = continues ? page.as : `made-${(state.made += 1)}`;
      if (state.loses > 0) {
        state.loses -= 1;
        throw new TypeError("fetch failed");
      }
      return { holder: state.holder, continues, answers: { q1: "a" } } as unknown as Paper;
    },
    () => `own-${(ids += 1)}`,
  );
  return { state, open };
}

test("a first visit has nothing to go on with", async () => {
  const { state, open } = server();
  assert.deepEqual(await open("one"), { paper: { holder: "made-1", continues: false, answers: { q1: "a" } }, typed: {} });
  assert.deepEqual(state.asked, [{ after: null, as: null }]);
  assert.equal(kept.size, 0);
});

test("a page that is loaded again goes on with what the server had not confirmed", async () => {
  const { state, open } = server();
  const { paper } = await open("one");
  paperBox("one").keep(paper.holder, { q3: "نص تجريبي" });
  const again = await open("one");
  assert.deepEqual(again.typed, { q3: "نص تجريبي" });
  assert.equal(again.paper.holder, "own-1");
  assert.deepEqual(state.asked[1], { after: "made-1", as: "own-1" });
  // Loaded once more before anything is confirmed: it is under the new holder now.
  assert.deepEqual((await open("one")).typed, { q3: "نص تجريبي" });
  assert.deepEqual(state.asked[2], { after: "own-1", as: "own-2" });
});

test("when the answer gets lost, the texts are not: the page asks with the same two again, also after another reload", async () => {
  const { state, open } = server();
  paperBox("one").keep((await open("one")).paper.holder, { q3: "نص تجريبي" });
  state.loses = 2;
  await assert.rejects(open("one"));
  await assert.rejects(open("one"));
  const again = await open("one");
  assert.deepEqual(again.typed, { q3: "نص تجريبي" });
  assert.deepEqual(state.asked.slice(1), Array(3).fill({ after: "made-1", as: "own-1" }));
});

test("another page had the attempt in between: what this one knew is older, and goes", async () => {
  const { state, open } = server();
  paperBox("one").keep((await open("one")).paper.holder, { q3: "نص قديم" });
  state.holder = "the laptop";
  assert.deepEqual((await open("one")).typed, {});
  assert.equal(kept.size, 0);
});

test("two that ask at once are one page", async () => {
  const { state, open } = server();
  paperBox("one").keep((await open("one")).paper.holder, { q3: "نص تجريبي" });
  const [first, second] = await Promise.all([open("one"), open("one")]);
  assert.equal(first, second);
  assert.equal(state.asked.length, 2);
  assert.deepEqual(first.typed, { q3: "نص تجريبي" });
});

test("each attempt has its own box, and leaving the account empties all of them (FR-015)", () => {
  kept.set("alshimy.code.v1.signup", "{}");
  paperBox("one").keep("h", { q1: "a" });
  paperBox("two").keep("h", { q1: "b" });
  paperBox("one").keep("h", null);
  assert.deepEqual([...kept.keys()], ["alshimy.code.v1.signup", "alshimy.paper.v1.two"]);
  paperBox("one").keep("h", { q1: "a" });
  forgetPapers();
  assert.deepEqual([...kept.keys()], ["alshimy.code.v1.signup"]);
});

test("a box that somebody changed, and a browser without one, cost nothing but the texts", async () => {
  const { open } = server();
  for (const broken of ["{", "null", "[]", '{"holder":1,"answers":{}}', '{"holder":"x"}', '{"holder":"x","answers":{"q1":5}}']) {
    kept.set("alshimy.paper.v1.one", broken);
    assert.deepEqual((await open("one")).typed, {});
  }
  refuses = true;
  paperBox("one").keep("h", { q1: "a" });
  assert.deepEqual((await open("one")).typed, {});
});
