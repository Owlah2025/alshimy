import type { SectionWire } from "@/lib/api/catalog";
import type { LessonMoveImpact } from "@/lib/api/authoring";

/**
 * Where one Lesson can be moved (D-119 item 9): every other Section of the same revision, in the
 * authored order. The server re-checks the destination under the Course lock and never finds a
 * Section of another Course, so this list is an offer, not the authority.
 */
export function lessonMoveTargets(
  sections: readonly Pick<SectionWire, "id" | "title_ar" | "title_en">[],
  currentSectionID: string,
  locale: "ar" | "en",
): { id: string; title: string }[] {
  return sections
    .filter((section) => section.id !== currentSectionID)
    .map((section) => ({ id: section.id, title: locale === "ar" ? section.title_ar : section.title_en }));
}

/**
 * The revision's moves as the Instructor reads them: the Lesson's title from this revision and how
 * many Students keep it. A move whose Lesson the revision no longer holds is dropped.
 */
export function describeMoveImpacts(
  impacts: readonly LessonMoveImpact[],
  sections: readonly Pick<SectionWire, "lessons">[],
  locale: "ar" | "en",
): { lessonID: string; title: string; keptForStudents: number }[] {
  const titles = new Map<string, string>();
  for (const section of sections) {
    for (const lesson of section.lessons ?? []) {
      titles.set(lesson.id, locale === "ar" ? lesson.title_ar : lesson.title_en);
    }
  }
  return impacts
    .filter((impact) => titles.has(impact.lesson_id))
    .map((impact) => ({
      lessonID: impact.lesson_id,
      title: titles.get(impact.lesson_id) ?? "",
      keptForStudents: impact.kept_for_students,
    }));
}
