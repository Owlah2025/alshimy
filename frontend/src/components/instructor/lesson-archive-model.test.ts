import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { lessonArchiveRefusal, lessonArchiveView, sectionDeletable } from "./lesson-archive-model";
import { ProblemError } from "../../lib/api/problem";

describe("lesson archive model", () => {
  it("archives published lessons and leaves drafts to delete", () => {
    assert.equal(lessonArchiveView({}), "draft");
    assert.equal(lessonArchiveView({ published: true }), "archivable");
    assert.equal(lessonArchiveView({ published: true, archived: true }), "archived");
  });

  it("refuses deleting a section that holds a published lesson", () => {
    assert.equal(sectionDeletable([]), true);
    assert.equal(sectionDeletable([{ published: false }, {}]), true);
    assert.equal(sectionDeletable([{}, { published: true }]), false);
  });

  it("names only the last-lesson refusal", () => {
    const problem = (code: string) =>
      new ProblemError({ type: "about:blank", title: "Conflict", status: 409, code: "STATE_CONFLICT", errors: [{ code }] });
    assert.equal(lessonArchiveRefusal(problem("LAST_LESSON")), "archiveRefusedLast");
    assert.equal(lessonArchiveRefusal(problem("LAST_LISTED_SECTION_LESSON")), "archiveRefusedListedSection");
    assert.equal(lessonArchiveRefusal(problem("LESSON_NOT_LIVE")), "archiveRefusedNotLive");
    assert.equal(lessonArchiveRefusal(problem("OTHER")), null);
    assert.equal(lessonArchiveRefusal(new Error("x")), null);
  });
});
