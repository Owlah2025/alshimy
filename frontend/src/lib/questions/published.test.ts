import assert from "node:assert/strict";
import { test } from "node:test";
import type { PublicQuestion } from "../api/public-types";
import { questionHref } from "../public-links";
import { aboutQuestion, answeredOn, kindOf, lineFacts, questionAddress } from "./published";

const question: PublicQuestion = {
  number: 7,
  slug: "سؤال-تجريبي",
  title: "سؤال تجريبي؟",
  category: { name: "فقه", slug: "فقه" },
  parts: ["text"],
  body: "",
  answered_at: "2026-12-16T22:30:00Z",
  answer: { text: "[نص رد الشيخ]", voice: null, lesson: null },
};

test("an address is a number, with or without the words of a title", () => {
  assert.deepEqual(questionAddress(encodeURIComponent("7-سؤال-تجريبي")), { number: 7, words: "سؤال-تجريبي" });
  assert.deepEqual(questionAddress("7-سؤال-تجريبي"), { number: 7, words: "سؤال-تجريبي" });
  assert.deepEqual(questionAddress("7"), { number: 7, words: "" });
  assert.deepEqual(questionAddress("7-"), { number: 7, words: "" });
  assert.deepEqual(questionAddress("12-3-ركعات"), { number: 12, words: "3-ركعات" });
  for (const wrong of ["", "-", "0", "0-x", "07", "+7", "7x", "7_x", "7.0", " 7", "٧", "سؤال", "1234567890", "%", "7-%E0%A4%A"]) {
    assert.equal(questionAddress(wrong), null, wrong);
  }
});

test("a page's own address is read back as it was written", () => {
  const address = questionHref(question).replace("/qa/", "");
  assert.deepEqual(questionAddress(address), { number: question.number, words: question.slug });
  assert.equal(questionHref(question), `/qa/7-${encodeURIComponent("سؤال-تجريبي")}`);
});

test("the kind of an answer names every part of it", () => {
  assert.equal(kindOf(["text"]), "رد مكتوب");
  assert.equal(kindOf(["voice"]), "رد صوتي");
  assert.equal(kindOf(["lesson"]), "رابط درس");
  assert.equal(kindOf(["voice", "lesson"]), "رد صوتي ورابط درس");
  assert.equal(kindOf(["text", "voice", "lesson"]), "رد مكتوب ورد صوتي ورابط درس");
  assert.equal(kindOf([]), "");
});

test("a line says the علم, when there is one, and the kind", () => {
  assert.equal(lineFacts(question), "فقه · رد مكتوب");
  assert.equal(lineFacts({ ...question, category: null, parts: ["voice"] }), "رد صوتي");
});

test("the day of an answer is the day in Cairo", () => {
  assert.equal(answeredOn(question, "2026-12-28"), "17 ديسمبر");
  assert.equal(answeredOn(question, "2027-01-01"), "17 ديسمبر 2026");
});

test("a search engine is told the written answer, and without one the title", () => {
  assert.equal(aboutQuestion(question), "[نص رد الشيخ]");
  assert.equal(aboutQuestion({ ...question, answer: { ...question.answer, text: null } }), "سؤال تجريبي؟");
});
