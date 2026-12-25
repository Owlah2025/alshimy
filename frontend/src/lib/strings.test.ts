import assert from "node:assert/strict";
import test from "node:test";

import { strings } from "./strings";

/** Every interface word: the texts, and the source of those that take a value. */
function* words(value: unknown): Generator<string> {
  if (typeof value === "string") yield value;
  else if (typeof value === "function") yield String(value);
  else if (value && typeof value === "object") for (const inner of Object.values(value)) yield* words(inner);
}

// FR-044, Q5: whoever fills the site does not have to know where files are kept.
test("no interface word names the storage", () => {
  const all = [...words(strings)];
  assert.ok(all.length > 500, "the words are found");
  assert.deepEqual(all.filter((word) => /\bR2\b/i.test(word)), []);
});

// Q14 of spec 007: one word for a password, on every page.
test("a password is «كلمة السر» everywhere", () => {
  assert.deepEqual([...words(strings)].filter((word) => /كلم(?:ة|تا|تي) (?:ال)?مرور/.test(word)), []);
});
