import assert from "node:assert/strict";
import { test } from "node:test";
import { minuteOf } from "./minute";

test("«من الدقيقة» as an admin writes it", () => {
  assert.equal(minuteOf("12:40"), 760);
  assert.equal(minuteOf("1:02:03"), 3723);
  assert.equal(minuteOf("0:05"), 5);
  assert.equal(minuteOf(" 90:00 "), 5400);
  // Whole minutes, without the seconds.
  assert.equal(minuteOf("12"), 720);
  assert.equal(minuteOf("١٢:٤٠"), 760);
});

test("nothing is no minute, and what is no time is wrong", () => {
  assert.equal(minuteOf(""), null);
  assert.equal(minuteOf("  "), null);
  for (const wrong of ["12:60", "12:4", "1:60:00", "1:2:03", "x", "-1:00", "12:40:", "1:00:00:00", "12.5"]) {
    assert.equal(minuteOf(wrong), undefined, wrong);
  }
});

test("a minute behind the end of the lesson is wrong, when its length is known", () => {
  assert.equal(minuteOf("10:00", 600), undefined);
  assert.equal(minuteOf("9:59", 600), 599);
  assert.equal(minuteOf("10:00", null), 600);
});
