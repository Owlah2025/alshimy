import assert from "node:assert/strict";
import { test } from "node:test";
import { slipIn } from "./email-slip";

test("the common slips of five mail services are recognised", () => {
  for (const [typed, meant] of [
    ["name@gmial.com", "name@gmail.com"],
    ["name@gmail.con", "name@gmail.com"],
    ["name@gmail.co", "name@gmail.com"],
    ["name@hotmial.com", "name@hotmail.com"],
    ["name@yaho.com", "name@yahoo.com"],
    ["name@outlok.com", "name@outlook.com"],
    ["name@iclod.com", "name@icloud.com"],
    [" Some.Name+tag@GMIAL.com \u200F", "Some.Name+tag@gmail.com"],
  ]) {
    assert.equal(slipIn(typed), meant, typed);
  }
});

test("a right address, an unknown one and half of one give nothing", () => {
  for (const typed of [
    "name@gmail.com", "name@hotmail.com", "name@yahoo.com", "name@yahoo.co.uk", "name@outlook.com", "name@icloud.com", "name@mail.com",
    "name@ymail.com", "name@email.com", "name@example.com", "name@constructor", "name@", "@gmial.com", "gmial.com", "a@b@gmial.com", "",
  ]) {
    assert.equal(slipIn(typed), null, typed);
  }
});

test("what is proposed is never a slip itself", () => {
  const proposed = slipIn("name@gmial.com")!;
  assert.equal(slipIn(proposed), null);
});
