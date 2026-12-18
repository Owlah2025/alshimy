import { ProblemError } from "../../lib/api/problem";

/** What the archive control shows for one Lesson (D-119). */
export type LessonArchiveView = "archived" | "archivable" | "draft";

/**
 * A published Lesson may be owned by Students, so it is archived instead of deleted; an archived
 * one only says so; a Lesson no published revision ever held is still a draft the builder deletes.
 * The server decides again under the Course lock.
 */
export function lessonArchiveView(lesson: { published?: boolean; archived?: boolean }): LessonArchiveView {
  if (lesson.archived) return "archived";
  if (lesson.published) return "archivable";
  return "draft";
}

/** The dictionary key for a refusal the server names, or null for anything else. */
export type LessonArchiveRefusal = "archiveRefusedLast" | "archiveRefusedListedSection" | "archiveRefusedNotLive";

const archiveRefusals: Record<string, LessonArchiveRefusal> = {
  LAST_LESSON: "archiveRefusedLast",
  LAST_LISTED_SECTION_LESSON: "archiveRefusedListedSection",
  LESSON_NOT_LIVE: "archiveRefusedNotLive",
};

export function lessonArchiveRefusal(error: unknown): LessonArchiveRefusal | null {
  if (!(error instanceof ProblemError)) return null;
  for (const violation of error.problem.errors ?? []) {
    const refusal = archiveRefusals[violation.code];
    if (refusal) return refusal;
  }
  return null;
}

/** A Section holding any published Lesson is never deleted; its Lessons are archived or moved. */
export function sectionDeletable(lessons: { published?: boolean }[]): boolean {
  return !lessons.some((lesson) => lesson.published);
}
