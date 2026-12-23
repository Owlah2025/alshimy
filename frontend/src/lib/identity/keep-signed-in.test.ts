import assert from "node:assert/strict";
import test from "node:test";
import { atWork, quietMs } from "./keep-signed-in";

test("work asks at most once in five minutes, and nothing asks by itself", () => {
  let time = 1_000;
  let asked = 0;
  const work = atWork(() => (asked += 1), () => time);
  work();
  time += quietMs - 1;
  work();
  assert.equal(asked, 0);
  time += 1;
  work();
  work();
  assert.equal(asked, 1);
  time += quietMs * 10;
  assert.equal(asked, 1);
  work();
  assert.equal(asked, 2);
});
