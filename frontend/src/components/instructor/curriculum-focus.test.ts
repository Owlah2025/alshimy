import assert from "node:assert/strict";
import { test } from "node:test";

import { activateLesson, openSection, resolveCurriculumFocus } from "./curriculum-focus";

const sections = [
  { id: "s1", lessons: [{ id: "l1" }, { id: "l2" }] },
  { id: "s2", lessons: [{ id: "l3" }] },
  { id: "s3", lessons: [] },
];

test("arrival opens the first section with no lesson active, or the lesson a link names", () => {
  assert.deepEqual(resolveCurriculumFocus(sections, { sectionID: null, lessonID: null }), { sectionID: "s1", lessonID: null });
  assert.deepEqual(resolveCurriculumFocus(sections, { sectionID: null, lessonID: null }, "l3"), { sectionID: "s2", lessonID: "l3" });
  // A link naming a lesson this draft does not hold is ignored.
  assert.deepEqual(resolveCurriculumFocus(sections, { sectionID: "s3", lessonID: null }, "gone"), { sectionID: "s3", lessonID: null });
  assert.deepEqual(resolveCurriculumFocus([], { sectionID: null, lessonID: null }), { sectionID: null, lessonID: null });
});

test("a re-read keeps the focus, follows a moved lesson and replaces what was deleted", () => {
  assert.deepEqual(resolveCurriculumFocus(sections, { sectionID: "s1", lessonID: "l2" }), { sectionID: "s1", lessonID: "l2" });
  const moved = [{ id: "s1", lessons: [{ id: "l1" }] }, { id: "s2", lessons: [{ id: "l3" }, { id: "l2" }] }];
  assert.deepEqual(resolveCurriculumFocus(moved, { sectionID: "s1", lessonID: "l2" }), { sectionID: "s2", lessonID: "l2" });
  assert.deepEqual(resolveCurriculumFocus(sections, { sectionID: "s2", lessonID: "deleted" }), { sectionID: "s2", lessonID: null });
  assert.deepEqual(resolveCurriculumFocus(sections, { sectionID: "deleted", lessonID: null }), { sectionID: "s1", lessonID: null });
});

test("only one section is open and only one lesson is active", () => {
  const focus = { sectionID: "s1", lessonID: "l1" };
  assert.deepEqual(openSection(sections, focus, "s2"), { sectionID: "s2", lessonID: null });
  assert.deepEqual(openSection(sections, focus, "s1"), { sectionID: null, lessonID: null });
  assert.deepEqual(activateLesson(focus, "s1", "l2"), { sectionID: "s1", lessonID: "l2" });
  assert.deepEqual(activateLesson(focus, "s1", "l1"), { sectionID: "s1", lessonID: null });
});

test("what the instructor just created opens; a bulk change opens nothing new", () => {
  const before = sections;
  const withSection = [...sections, { id: "s4", lessons: [] }];
  assert.deepEqual(resolveCurriculumFocus(withSection, { sectionID: "s1", lessonID: "l1" }, null, before), { sectionID: "s4", lessonID: null });
  const withLesson = [{ id: "s1", lessons: [{ id: "l1" }, { id: "l2" }] }, { id: "s2", lessons: [{ id: "l3" }, { id: "l9" }] }, { id: "s3", lessons: [] }];
  assert.deepEqual(resolveCurriculumFocus(withLesson, { sectionID: "s1", lessonID: "l1" }, null, before), { sectionID: "s2", lessonID: "l9" });
  const restored = [...withLesson, { id: "s5", lessons: [{ id: "l10" }] }];
  assert.deepEqual(resolveCurriculumFocus(restored, { sectionID: "s1", lessonID: "l1" }, null, before), { sectionID: "s1", lessonID: "l1" });
});
