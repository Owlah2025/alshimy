import assert from "node:assert/strict";
import { test } from "node:test";

import {
  checkMatches,
  matchFiles,
  normalizeName,
  suggestedTitle,
  titleSimilarity,
  type MatchRow,
  type MatchSection,
} from "./smart-matching";

const LIMITS = { contentTypes: ["video/mp4"], maxBytes: 2 * 1024 * 1024 * 1024 };
const mp4 = (name: string, size = 100) => ({ name, size, type: "video/mp4" });

const sections: MatchSection[] = [
  {
    id: "s1",
    title_ar: "النهايات",
    title_en: "Limits",
    lessons: [
      { id: "l1", title_ar: "تعريف النهاية", title_en: "Limit definition", video_asset_version_id: "v1" },
      { id: "l2", title_ar: "قوانين النهايات", title_en: "Limit laws" },
    ],
  },
  {
    id: "s2",
    title_ar: "الاشتقاق",
    title_en: "Derivatives",
    lessons: [
      { id: "l3", title_ar: "تعريف المشتقة", title_en: "Derivative definition" },
      { id: "l4", title_ar: "قاعدة السلسلة", title_en: "Chain rule" },
      { id: "l5", title_ar: "قاعدة لوبيتال", title_en: "L'Hopital's rule", archived: true },
      { id: "l6", title_ar: "منسوخ", title_en: "Copied lesson", media_copy_state: "PENDING" },
    ],
  },
];

test("names are normalized across scripts, digits and separators", () => {
  assert.equal(normalizeName("02-03_Chain.Rule (v2).MP4"), "02 03 chain rule v2");
  assert.equal(normalizeName("٠٢-٠٣ قاعدة السلسلة.mp4"), "02 03 قاعده السلسله");
  assert.equal(suggestedTitle("02-03 Chain rule (phone recording).mov"), "Chain rule (phone recording)");
  assert.equal(suggestedTitle("Taylor polynomials intro.mp4"), "Taylor polynomials intro");
  assert.ok(titleSimilarity("derivative definition final.mp4", "Derivative definition") === 1);
  assert.equal(titleSimilarity("random.mp4", "Chain rule"), 0);
});

test("proposals come from position, lesson number and title words, each with its reason", () => {
  const rows = matchFiles(
    [
      mp4("02-02 chain rule (phone).mp4"),
      mp4("L3 derivative.mp4"),
      mp4("limit laws re-recorded.mp4"),
      mp4("٠١-٠١ تعريف.mp4"),
      mp4("قاعدة السلسلة.mp4"),
    ],
    sections,
  );
  assert.deepEqual(rows.map((row) => row.destination), [
    { kind: "LESSON", lessonID: "l4" },
    { kind: "LESSON", lessonID: "l3" },
    { kind: "LESSON", lessonID: "l2" },
    { kind: "LESSON", lessonID: "l1" },
    { kind: "LESSON", lessonID: "l4" },
  ]);
  assert.deepEqual(rows[0].reason, { kind: "POSITION", section: 2, lesson: 2 });
  assert.deepEqual(rows[1].reason, { kind: "NUMBER", lesson: 3 });
  assert.deepEqual(rows[2].reason, { kind: "TITLE" });
  assert.ok(rows[0].score >= 0.8 && rows[2].score < 0.95);
  assert.equal(rows[0].proposedLessonID, "l4");
});

test("archived lessons and lessons still being copied are never proposed", () => {
  const rows = matchFiles([mp4("lhopital rule.mp4"), mp4("02-03 something.mp4"), mp4("copied lesson.mp4")], sections);
  for (const row of rows) {
    assert.notEqual(row.destination.kind === "LESSON" && row.destination.lessonID, "l5");
    assert.notEqual(row.destination.kind === "LESSON" && row.destination.lessonID, "l6");
  }
});

test("an unmatched file starts as a new lesson titled in its own script, in the last section", () => {
  const [english, arabic] = matchFiles([mp4("Taylor polynomials intro.mp4"), mp4("متسلسلات تايلور.mp4")], sections);
  assert.deepEqual(english.destination, { kind: "NEW", sectionID: "s2", titleAr: "", titleEn: "Taylor polynomials intro" });
  assert.deepEqual(arabic.destination, { kind: "NEW", sectionID: "s2", titleAr: "متسلسلات تايلور", titleEn: "" });
  assert.equal(english.proposedLessonID, null);
  // With no section at all there is nowhere to propose: the row is unmatched.
  assert.deepEqual(matchFiles([mp4("x.mp4")], [])[0].destination, { kind: "NONE" });
});

const row = (destination: MatchRow["destination"], file = mp4("f.mp4")): MatchRow => ({
  file,
  destination,
  proposedLessonID: null,
  score: 0,
  reason: null,
});

test("duplicates, unmatched files and untitled new lessons block confirmation", () => {
  const blocked = checkMatches(
    [
      row({ kind: "LESSON", lessonID: "l2" }),
      row({ kind: "LESSON", lessonID: "l2" }),
      row({ kind: "NONE" }),
      row({ kind: "NEW", sectionID: "s1", titleAr: "عنوان", titleEn: " " }),
      row({ kind: "LESSON", lessonID: "l5" }),
    ],
    sections,
    LIMITS,
  );
  assert.deepEqual(blocked.issues, [["DUPLICATE"], ["DUPLICATE"], ["UNMATCHED"], ["TITLE_MISSING"], ["UNMATCHED"]]);
  assert.equal(blocked.unresolved, 5);
  assert.equal(blocked.canConfirm, false);
});

test("a resolved batch counts fills, replacements, new lessons and skips", () => {
  const checked = checkMatches(
    [
      row({ kind: "LESSON", lessonID: "l1" }),
      row({ kind: "LESSON", lessonID: "l2" }),
      row({ kind: "NEW", sectionID: "s2", titleAr: "تايلور", titleEn: "Taylor" }),
      row({ kind: "SKIP" }, { name: "notes.pdf", size: 10, type: "application/pdf" }),
    ],
    sections,
    LIMITS,
  );
  assert.deepEqual(checked.issues, [[], [], [], []]);
  assert.equal(checked.replacements, 1);
  assert.equal(checked.fills, 1);
  assert.equal(checked.newLessons, 1);
  assert.equal(checked.skipped, 1);
  assert.equal(checked.uploads, 3);
  assert.equal(checked.canConfirm, true);
});

test("a file that is not an accepted video, or is too large, must be skipped", () => {
  const checked = checkMatches(
    [
      row({ kind: "LESSON", lessonID: "l2" }, { name: "a.mov", size: 10, type: "video/quicktime" }),
      row({ kind: "LESSON", lessonID: "l3" }, { name: "b.mp4", size: LIMITS.maxBytes + 1, type: "video/mp4" }),
    ],
    sections,
    LIMITS,
  );
  assert.deepEqual(checked.issues, [["NOT_A_VIDEO"], ["TOO_LARGE"]]);
  assert.equal(checked.canConfirm, false);
  // Nothing to upload is not a confirmable batch either.
  assert.equal(checkMatches([row({ kind: "SKIP" })], sections, LIMITS).canConfirm, false);
});

test("one run of digits is never split into a section and a lesson", () => {
  // "12" is lesson twelve or nothing, never Section 1 Lesson 2; a year is not a position either.
  for (const name of ["12 limit laws.mp4", "11 intro.mp4", "101 lecture.mp4", "2024-05 recording.mp4", "1080p export.mp4"]) {
    const [row] = matchFiles([mp4(name)], sections);
    assert.notEqual(row.reason?.kind, "POSITION", name);
  }
  // The title still decides when it can.
  const [laws] = matchFiles([mp4("12 limit laws.mp4")], sections);
  assert.deepEqual(laws.destination, { kind: "LESSON", lessonID: "l2" });
  assert.deepEqual(laws.reason, { kind: "TITLE" });
  // Separated and lettered positions still count.
  for (const name of ["2-1 x.mp4", "2.1 x.mp4", "s2l1 x.mp4", "S2 L1 x.mp4"]) {
    const [row] = matchFiles([mp4(name)], sections);
    assert.deepEqual(row.reason, { kind: "POSITION", section: 2, lesson: 1 }, name);
  }
});

test("a lesson whose video is already in the upload queue blocks confirmation", () => {
  const checked = checkMatches([row({ kind: "LESSON", lessonID: "l2" })], sections, LIMITS, new Set(["l2"]));
  assert.deepEqual(checked.issues, [["IN_QUEUE"]]);
  assert.equal(checked.canConfirm, false);
});
