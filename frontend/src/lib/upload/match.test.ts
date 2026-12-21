import assert from "node:assert/strict";
import { test } from "node:test";
import { inParallel, lessonForName, matchStates, numberInName } from "./match";

const lessons = Array.from({ length: 45 }, (_, index) => ({
  id: `lesson-${index + 1}`,
  number: index + 1,
  audio: index === 6 ? { url: "x" } : null,
}));

/** Forty names as recordings come (SC-003), each with the lesson a person would put it on. */
const names: [string, number][] = [
  ["التوحيد 01.mp3", 1],
  ["التوحيد 02.mp3", 2],
  ["التوحيد ٠٣.mp3", 3],
  ["التوحيد ٤.mp3", 4],
  ["شرح كتاب التوحيد - الدرس 5.mp3", 5],
  ["شرح كتاب التوحيد - الدرس ٦.mp3", 6],
  ["الدرس 07.mp3", 7],
  ["الدرس رقم 8.mp3", 8],
  ["درس-09.mp3", 9],
  ["درس_10.mp3", 10],
  ["tawheed-11.mp3", 11],
  ["tawheed_12.mp3", 12],
  ["Tawheed 13.MP3", 13],
  ["tawheed14.mp3", 14],
  ["lesson-15-final.mp3", 15],
  ["lesson (16).mp3", 16],
  ["Lesson#17.mp3", 17],
  ["018.mp3", 18],
  ["19.mp3", 19],
  ["٢٠.mp3", 20],
  ["التوحيد ۲۱.mp3", 21],
  ["درس ۲۲ - باب الآنية.mp3", 22],
  ["23 - باب السواك.mp3", 23],
  ["24- كتاب الطهارة.mp3", 24],
  ["(25) كتاب الطهارة.mp3", 25],
  ["2026-10-04 درس 26.mp3", 26],
  ["2026-10-11 tawheed 27.mp3", 27],
  ["التوحيد 1448 - 28.mp3", 28],
  ["متن 2 درس 29.mp3", 29],
  ["abi-shuja-30.mp3", 30],
  ["abi.shuja.31.mp3", 31],
  ["abi shuja 32 .mp3", 32],
  ["التوحيد٣٣.mp3", 33],
  ["tawheed-034.mp3", 34],
  ["درس 35.mp3.mp3", 35],
  ["rec_20261104_36.mp3", 36],
  ["ص 37.mp3", 37],
  ["38_التوحيد_نهائي.mp3", 38],
  // The rule reads the last number, so these two need the admin.
  ["39 - نسخة 2.mp3", 39],
  ["التوحيد الأربعون.mp3", 40],
];

test("bulk audio matching: at least 38 of 40 file names need no correction (SC-003)", () => {
  assert.equal(names.length, 40);
  const missed = names.filter(([name, number]) => lessonForName(name, lessons)?.number !== number);
  assert.deepEqual(
    missed.map(([name]) => name),
    ["39 - نسخة 2.mp3", "التوحيد الأربعون.mp3"],
  );
});

test("bulk audio matching: the digits of the extension are not a lesson number", () => {
  assert.equal(numberInName("مقدمة.mp3"), null);
  assert.equal(numberInName("مقدمة.MP3"), null);
  assert.equal(numberInName("7.mp3"), 7);
  assert.equal(numberInName("درس 1.5"), 5);
});

test("bulk audio matching: a number no lesson has stays unmatched", () => {
  assert.equal(lessonForName("التوحيد 99.mp3", lessons), null);
});

test("bulk audio matching: replacing, conflicts and skips are told apart", () => {
  const rows = [
    { lessonID: "lesson-1", skipped: false },
    { lessonID: "lesson-7", skipped: false },
    { lessonID: null, skipped: false },
    { lessonID: "lesson-3", skipped: false },
    { lessonID: "lesson-3", skipped: false },
  ];
  assert.deepEqual(matchStates(rows, lessons), ["matched", "replace", "unmatched", "conflict", "conflict"]);
  rows[4].skipped = true;
  assert.deepEqual(matchStates(rows, lessons), ["matched", "replace", "unmatched", "matched", "skipped"]);
});

test("bulk audio matching: uploads run at most three at a time, and all of them run", async () => {
  let running = 0;
  let most = 0;
  const done: number[] = [];
  await inParallel([1, 2, 3, 4, 5, 6, 7], 3, async (item) => {
    running += 1;
    most = Math.max(most, running);
    await new Promise((resolve) => setTimeout(resolve, 2));
    running -= 1;
    done.push(item);
  });
  assert.equal(most, 3);
  assert.deepEqual(done.sort(), [1, 2, 3, 4, 5, 6, 7]);
});
