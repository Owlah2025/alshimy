import type { CopyTarget, LessonCopy } from "../../lib/api/authoring";

export type LessonCopyResult = { key: "copyDoneStructure" | "copyDoneFull" | "copyDoneFullSkipped"; count: number };

/** What the builder says once a copy is created. A full copy is not publishable until its media is ready. */
export function lessonCopyResult(copy: Pick<LessonCopy, "mode" | "media_copies" | "media_skipped">): LessonCopyResult {
  if (copy.media_skipped > 0) return { key: "copyDoneFullSkipped", count: copy.media_skipped };
  // A structure copy, or a full copy of a Lesson that had no media yet, leaves the media to add.
  if (copy.mode === "STRUCTURE_ONLY" || copy.media_copies === 0) return { key: "copyDoneStructure", count: 0 };
  return { key: "copyDoneFull", count: copy.media_copies };
}

/** Only Courses with at least one Section can receive a copy. */
export function copyableTargets(targets: CopyTarget[]): CopyTarget[] {
  return targets.filter((target) => target.sections.length > 0);
}
