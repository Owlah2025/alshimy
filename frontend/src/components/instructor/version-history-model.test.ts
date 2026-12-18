import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { restorePreviewLines } from "./version-history-model";

const labels = {
  historyPreviewCounts: "S={sections} L={lessons}",
  historyPreviewKept: "kept {count}",
  historyPreviewMoved: "moved {count}",
  historyPreviewReplaces: "replaces",
  historyUntouched: "untouched",
};

describe("restore preview lines", () => {
  it("says only what the server reported, always ending with what restore never touches", () => {
    const base = {
      source_revision_id: "r1", source_revision_number: 1, mode: "FULL_CONTENT" as const,
      sections: 2, lessons: 5, kept_lessons: 0, moved_lessons: 0, replaces_draft_changes: false,
    };
    assert.deepEqual(restorePreviewLines(base, labels), ["S=2 L=5", "untouched"]);
    assert.deepEqual(
      restorePreviewLines({ ...base, kept_lessons: 1, moved_lessons: 2, replaces_draft_changes: true }, labels),
      ["S=2 L=5", "kept 1", "moved 2", "replaces", "untouched"],
    );
  });
});
