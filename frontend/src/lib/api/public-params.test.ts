import assert from "node:assert/strict";
import { test } from "node:test";
import { lessonNumberParam, pageParam, publicPath, slugParam, textParam } from "./public-params";

test("an Arabic name is decoded, and its two spellings are one", () => {
  assert.equal(slugParam(encodeURIComponent("شرح-الأربعين-النووية")), "شرح-الأربعين-النووية");
  assert.equal(slugParam(encodeURIComponent("الأربعين".normalize("NFD"))), "الأربعين".normalize("NFC"));
  for (const broken of ["%", "%E0%A4%A", "%D8", ""]) assert.equal(slugParam(broken), null, broken);
});

test("a lesson's number has one spelling", () => {
  assert.equal(lessonNumberParam("0"), 0);
  assert.equal(lessonNumberParam("3"), 3);
  assert.equal(lessonNumberParam("120"), 120);
  for (const wrong of ["03", "", "-1", "+3", "3.0", "1e3", " 3", "٣", "%33", "1234567", "three"]) {
    assert.equal(lessonNumberParam(wrong), null, wrong);
  }
});

test("a page is a whole number from 1", () => {
  assert.equal(pageParam(undefined), 1);
  assert.equal(pageParam("2"), 2);
  for (const wrong of ["", "0", "-1", "01", "1.5", "x", ["1", "2"]]) assert.equal(pageParam(wrong), null, String(wrong));
});

test("the API path escapes the name and drops empty filters", () => {
  assert.equal(publicPath(["series", "أ/ب?c", "lessons", 3]), "/series/%D8%A3%2F%D8%A8%3Fc/lessons/3");
  assert.equal(publicPath(["series"], { category: "", page: 2, status: "ongoing" }), "/series?page=2&status=ongoing");
  assert.equal(textParam(["a", "b"]), "a,b");
  assert.equal(textParam(undefined), "");
});
