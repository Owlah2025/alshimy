import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { copyableTargets, lessonCopyResult } from "./lesson-copy-model";

describe("lesson copy model", () => {
  it("names what each copy did", () => {
    assert.deepEqual(lessonCopyResult({ mode: "STRUCTURE_ONLY", media_copies: 0, media_skipped: 0 }), { key: "copyDoneStructure", count: 0 });
    assert.deepEqual(lessonCopyResult({ mode: "FULL_LESSON", media_copies: 3, media_skipped: 0 }), { key: "copyDoneFull", count: 3 });
    assert.deepEqual(lessonCopyResult({ mode: "FULL_LESSON", media_copies: 1, media_skipped: 2 }), { key: "copyDoneFullSkipped", count: 2 });
    assert.deepEqual(lessonCopyResult({ mode: "FULL_LESSON", media_copies: 0, media_skipped: 0 }), { key: "copyDoneStructure", count: 0 });
  });

  it("offers only Courses that have a Section", () => {
    const targets = [
      { course_id: "a", title_ar: "أ", title_en: "A", sections: [] },
      { course_id: "b", title_ar: "ب", title_en: "B", sections: [{ section_id: "s", title_ar: "ق", title_en: "S" }] },
    ];
    assert.deepEqual(copyableTargets(targets).map((target) => target.course_id), ["b"]);
  });
});
