import assert from "node:assert/strict";
import { test } from "node:test";
import { countOf, lessonLength, totalLength, videoLength, type CountedNoun } from "./count";

test("every noun follows the Arabic number groups", () => {
  const written: Record<CountedNoun, Record<number, string>> = {
    lesson: {
      0: "لا دروس", 1: "درس واحد", 2: "درسان", 3: "3 دروس", 10: "10 دروس", 11: "11 درسًا", 24: "24 درسًا",
      99: "99 درسًا", 100: "100 درس", 101: "101 درس", 102: "102 درس", 103: "103 دروس", 111: "111 درسًا", 600: "600 درس",
    },
    series: { 0: "لا سلاسل", 1: "سلسلة واحدة", 2: "سلسلتان", 5: "5 سلاسل", 12: "12 سلسلة", 100: "100 سلسلة" },
    hour: { 1: "ساعة واحدة", 2: "ساعتان", 3: "3 ساعات", 31: "31 ساعة", 100: "100 ساعة" },
    minute: { 0: "أقل من دقيقة", 1: "دقيقة واحدة", 2: "دقيقتان", 7: "7 دقائق", 42: "42 دقيقة", 120: "120 دقيقة" },
    sermon: { 0: "لا مواعظ", 1: "موعظة واحدة", 2: "موعظتان", 4: "4 مواعظ", 18: "18 موعظة", 200: "200 موعظة" },
    adminLesson: { 0: "0 درس", 1: "درس واحد", 2: "درسين", 3: "3 دروس", 10: "10 دروس", 24: "24 درس", 100: "100 درس" },
    video: { 0: "0 فيديو", 1: "فيديو واحد", 2: "2 فيديو", 5: "5 فيديو", 26: "26 فيديو", 1000: "1000 فيديو" },
    question: { 0: "0 سؤال", 1: "سؤال واحد", 2: "سؤالين", 3: "3 أسئلة", 10: "10 أسئلة", 11: "11 سؤال", 100: "100 سؤال" },
    attempt: { 0: "0 محاولة", 1: "محاولة واحدة", 2: "محاولتين", 4: "4 محاولات", 11: "11 محاولة", 100: "100 محاولة" },
    point: { 0: "0 درجة", 1: "درجة", 2: "درجتين", 5: "5 درجات", 15: "15 درجة", 100: "100 درجة" },
    choiceQuestion: { 1: "سؤال اختيار", 2: "سؤالين اختيار", 5: "5 أسئلة اختيار", 12: "12 سؤال اختيار" },
    essayQuestion: { 1: "سؤال مقالي", 2: "سؤالين مقاليين", 3: "3 أسئلة مقالية", 100: "100 سؤال مقالي" },
    student: { 0: "0 طالب", 1: "طالب واحد", 2: "طالبين", 3: "3 طلاب", 11: "11 طالب", 100: "100 طالب" },
    second: { 1: "ثانية واحدة", 2: "ثانيتين", 3: "3 ثواني", 10: "10 ثواني", 11: "11 ثانية", 30: "30 ثانية" },
    adminAnswer: { 0: "0 رد", 1: "رد واحد", 2: "ردين", 3: "3 ردود", 11: "11 رد", 100: "100 رد" },
    result: { 0: "لا نتائج", 1: "نتيجة واحدة", 2: "نتيجتان", 9: "9 نتائج", 30: "30 نتيجة", 100: "100 نتيجة" },
  };
  for (const [noun, cases] of Object.entries(written)) {
    for (const [count, words] of Object.entries(cases)) {
      assert.equal(countOf(Number(count), noun as CountedNoun), words);
    }
  }
});

test("a lesson is written in minutes and a series in hours", () => {
  assert.equal(lessonLength(2535), "42 دقيقة");
  assert.equal(lessonLength(4500), "75 دقيقة");
  assert.equal(lessonLength(20), "أقل من دقيقة");
  assert.equal(totalLength(31 * 3600 + 120), "31 ساعة");
  assert.equal(totalLength(3600), "ساعة واحدة");
  assert.equal(totalLength(1500), "25 دقيقة");
});

test("the import table writes minutes, and hours from one hour", () => {
  assert.equal(videoLength(20), "1 د");
  assert.equal(videoLength(47 * 60), "47 د");
  assert.equal(videoLength(59 * 60 + 40), "1:00 س");
  assert.equal(videoLength(72 * 60), "1:12 س");
  assert.equal(videoLength(10 * 3600), "10:00 س");
});
