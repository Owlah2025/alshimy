import type { AuthoringSectionKey } from "./authoring-plan";

/**
 * The course builder's steps as they appear in the address bar (D-119 item 13).
 *
 * One step is active at a time and every step can be reached directly, so a step is a place, not a
 * stage: `?step=` names it, a link can open it, and a reload keeps it. The slugs are the reader's
 * words for each step rather than the enum, and they are stable — they end up in bookmarks.
 */
export const STEP_SLUG: Record<AuthoringSectionKey, string> = {
  BASICS: "basics",
  DETAILS: "academic",
  PREVIEW: "cover",
  CURRICULUM: "curriculum",
  PRICING: "pricing",
  REVIEW: "publish",
};

const STEP_BY_SLUG = new Map(
  (Object.entries(STEP_SLUG) as [AuthoringSectionKey, string][]).map(([key, slug]) => [slug, key]),
);

/**
 * The step a page load should open: the one the address names when it is a step this course
 * shows, otherwise where the work continues. An unknown or unavailable slug is ignored rather than
 * reported, because the only thing a reader can do with it is be sent somewhere useful.
 */
export function stepFromSearch(
  search: string,
  available: readonly AuthoringSectionKey[],
  fallback: AuthoringSectionKey,
): AuthoringSectionKey {
  const slug = new URLSearchParams(search).get("step");
  const named = slug ? STEP_BY_SLUG.get(slug.toLowerCase()) : undefined;
  if (named && available.includes(named)) return named;
  return available.includes(fallback) ? fallback : (available[0] ?? fallback);
}

/** The Lesson a link asks the curriculum to open, if any. */
export function lessonFromSearch(search: string): string | null {
  const lesson = new URLSearchParams(search).get("lesson");
  return lesson && lesson.trim() !== "" ? lesson : null;
}

/**
 * The query string for a step, keeping every parameter the builder does not own. `lesson` is
 * dropped when leaving the curriculum: it only means something there.
 */
export function searchForStep(
  search: string,
  step: AuthoringSectionKey,
  lesson?: string | null,
): string {
  const params = new URLSearchParams(search);
  params.set("step", STEP_SLUG[step]);
  if (step === "CURRICULUM" && lesson) params.set("lesson", lesson);
  else if (step !== "CURRICULUM" || lesson === null) params.delete("lesson");
  const text = params.toString();
  return text ? `?${text}` : "";
}

/** The steps either side of the active one, among those this course shows. */
export function stepNeighbours(
  available: readonly AuthoringSectionKey[],
  active: AuthoringSectionKey,
): { previous?: AuthoringSectionKey; next?: AuthoringSectionKey } {
  const index = available.indexOf(active);
  if (index < 0) return {};
  return { previous: available[index - 1], next: available[index + 1] };
}
