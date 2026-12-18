/**
 * Which Section is open and which Lesson is active in the curriculum step (D-119 item 13): one
 * open Section and at most one active Lesson, whose editor is the only one on the screen.
 *
 * The focus survives a re-read of the course. A Lesson that moved to another Section is followed
 * there; a Section or Lesson that no longer exists falls back to something that does, so the step
 * never shows nothing because what it pointed at was deleted.
 */
export type CurriculumFocus = { sectionID: string | null; lessonID: string | null };

type FocusSection = { id: string; lessons?: { id: string }[] | null };

function sectionHolding(sections: readonly FocusSection[], lessonID: string | null) {
  if (!lessonID) return undefined;
  return sections.find((section) => (section.lessons ?? []).some((lesson) => lesson.id === lessonID));
}

/**
 * The one Section or Lesson that appeared since the previous read, if exactly one did: what the
 * Instructor just created, and so what they are about to work on. A restore or anything else that
 * adds several at once names none of them.
 */
function singleAddition(previous: readonly FocusSection[] | null, sections: readonly FocusSection[]) {
  if (!previous) return null;
  const knownSections = new Set(previous.map((section) => section.id));
  const knownLessons = new Set(previous.flatMap((section) => (section.lessons ?? []).map((lesson) => lesson.id)));
  const addedSections = sections.filter((section) => !knownSections.has(section.id));
  const addedLessons = sections.flatMap((section) =>
    (section.lessons ?? []).filter((lesson) => !knownLessons.has(lesson.id)).map((lesson) => ({ section, lesson })),
  );
  if (addedSections.length === 1 && addedLessons.length === 0) return { sectionID: addedSections[0].id, lessonID: null };
  if (addedSections.length === 0 && addedLessons.length === 1) {
    return { sectionID: addedLessons[0].section.id, lessonID: addedLessons[0].lesson.id };
  }
  return null;
}

export function resolveCurriculumFocus(
  sections: readonly FocusSection[],
  current: CurriculumFocus,
  requestedLessonID: string | null = null,
  previous: readonly FocusSection[] | null = null,
): CurriculumFocus {
  const requested = sectionHolding(sections, requestedLessonID);
  if (requested) return { sectionID: requested.id, lessonID: requestedLessonID };

  const added = singleAddition(previous, sections);
  if (added) return added;

  const holding = sectionHolding(sections, current.lessonID);
  if (holding) return { sectionID: holding.id, lessonID: current.lessonID };

  const open = sections.find((section) => section.id === current.sectionID);
  if (open) return { sectionID: open.id, lessonID: null };
  return { sectionID: sections[0]?.id ?? null, lessonID: null };
}

/** Opening a Section closes the others, and leaves a Lesson active only if it is in that Section. */
export function openSection(
  sections: readonly FocusSection[],
  current: CurriculumFocus,
  sectionID: string,
): CurriculumFocus {
  if (current.sectionID === sectionID) return { sectionID: null, lessonID: null };
  const holding = sectionHolding(sections, current.lessonID);
  return { sectionID, lessonID: holding?.id === sectionID ? current.lessonID : null };
}

/** Activating the active Lesson again closes its editor; any other Lesson replaces it. */
export function activateLesson(current: CurriculumFocus, sectionID: string, lessonID: string): CurriculumFocus {
  if (current.lessonID === lessonID) return { sectionID, lessonID: null };
  return { sectionID, lessonID };
}
