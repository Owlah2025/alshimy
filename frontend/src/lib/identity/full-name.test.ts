import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

import { cleanName, firstName, nameMistake, nameWords, onlyMarks } from "./full-name";

/** The table of `backend/internal/identity`, so the page never says something else than the server (BR-A2, FR-002). */
const table = JSON.parse(
  fs.readFileSync(path.join(process.cwd(), "..", "backend", "internal", "identity", "testdata", "full_names.json"), "utf8"),
) as { typed: string; name?: string; refused?: string }[];

test("a name is taken or refused as the server does it", () => {
  assert.ok(table.length >= 20);
  for (const { typed, name, refused } of table) {
    assert.equal(nameMistake(typed), refused ?? null, JSON.stringify(typed));
    if (name !== undefined) assert.equal(cleanName(typed), name);
  }
});

test("the hint counts words without what nobody sees", () => {
  assert.equal(nameWords(""), 0);
  assert.equal(nameWords(" \u200f "), 0);
  assert.equal(nameWords("  سارة   أحمد "), 2);
  assert.equal(nameWords("عبد الله"), 2);
});

test("somebody is greeted with the first name, and with both words of «عبد الله»", () => {
  assert.equal(firstName("سارة أحمد محمود"), "سارة");
  assert.equal(firstName("عبد الله سالم أحمد"), "عبد الله");
  assert.equal(firstName("أبو بكر سالم"), "أبو بكر");
  assert.equal(firstName("سارة"), "سارة");
  assert.equal(firstName(""), "");
});

test("vowel signs and stretched letters are told apart from other letters", () => {
  assert.equal(onlyMarks("سارة أحمد محمّد"), true);
  assert.equal(onlyMarks("ســارة أحمد محمود"), true);
  assert.equal(onlyMarks("سارة أحمد Mahmoud"), false);
  assert.equal(onlyMarks("سارة أحمد محمود"), false);
  assert.equal(onlyMarks("سارة أحمد 2"), false);
});
