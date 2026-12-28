import assert from "node:assert/strict";
import { test } from "node:test";
import { fetchOnce } from "./fetch-once";

test("a part is asked for once, also when two ask at the same time, and is at hand afterwards", async () => {
  let asked = 0;
  const part = fetchOnce(async () => {
    asked++;
    return "a menu";
  });
  assert.equal(part.now(), null);
  assert.equal(asked, 0);
  assert.deepEqual(await Promise.all([part.get(), part.get()]), ["a menu", "a menu"]);
  assert.equal(await part.get(), "a menu");
  assert.equal(asked, 1);
  assert.equal(part.now(), "a menu");
});

test("after a line that broke, the next call asks again", async () => {
  let asked = 0;
  const part = fetchOnce(async () => {
    if (++asked === 1) throw new Error("no line");
    return "a menu";
  });
  await assert.rejects(part.get(), /no line/);
  assert.equal(part.now(), null);
  assert.equal(await part.get(), "a menu");
  assert.equal(asked, 2);
});
