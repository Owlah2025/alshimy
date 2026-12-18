import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { describeMoveImpacts, lessonMoveTargets } from "./lesson-move-model";

const sections = [
  { id: "a", title_ar: "أ", title_en: "A", lessons: [{ id: "l1", title_ar: "د١", title_en: "L1" }] },
  { id: "b", title_ar: "ب", title_en: "B", lessons: [{ id: "l2", title_ar: "د٢", title_en: "L2" }] },
  { id: "c", title_ar: "ج", title_en: "C", lessons: [] },
];

describe("lessonMoveTargets", () => {
  it("offers every other section of the revision, in order, never the current one", () => {
    assert.deepEqual(lessonMoveTargets(sections, "b", "en"), [
      { id: "a", title: "A" },
      { id: "c", title: "C" },
    ]);
    assert.deepEqual(lessonMoveTargets(sections, "a", "ar").map((target) => target.title), ["ب", "ج"]);
  });

  it("offers nothing when the revision has one section", () => {
    assert.deepEqual(lessonMoveTargets([sections[0]], "a", "en"), []);
  });
});

describe("describeMoveImpacts", () => {
  it("titles each move from the revision and keeps its count", () => {
    const impacts = [
      { lesson_id: "l2", from_section_id: "a", to_section_id: "b", kept_for_students: 3 },
      { lesson_id: "gone", from_section_id: "a", to_section_id: "c", kept_for_students: 1 },
    ];
    assert.deepEqual(describeMoveImpacts(impacts, sections as never, "en"), [
      { lessonID: "l2", title: "L2", keptForStudents: 3 },
    ]);
  });
});
