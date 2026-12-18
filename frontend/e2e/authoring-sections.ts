import { expect, type Page } from "@playwright/test";

/**
 * The Instructor course builder shows one active step at a time (D-119 item 13; see
 * `src/components/instructor/authoring-workflow.tsx`). Every step stays directly reachable from the
 * step list, and `?step=` names it in the address.
 *
 * The suites below this helper assert against the panels themselves — the curriculum, the media
 * uploads, the publication checklist — rather than against how they are revealed. Each one opens
 * the step whose panel it is about to use. The builder's own behaviour is asserted in
 * `instructor-authoring-workflow.spec.ts` and must not be proved here.
 */
export const AUTHORING_SECTIONS = [
  "BASICS",
  "DETAILS",
  "PREVIEW",
  "CURRICULUM",
  "PRICING",
  "REVIEW",
] as const;

export type AuthoringSection = (typeof AUTHORING_SECTIONS)[number];

/**
 * Opens one builder step, and does nothing if it is already the active one.
 *
 * A revision that is with an administrator, or no longer editable, has no builder at all; callers
 * that pass through that state assert their own panels and fail on those locators.
 */
export async function openAuthoringSection(page: Page, section: AuthoringSection): Promise<void> {
  const step = page.getByTestId(`authoring-toggle-${section}`);
  await expect(step).toBeVisible();
  if ((await step.getAttribute("aria-current")) !== "step") {
    await step.click();
  }
  await expect(step).toHaveAttribute("aria-current", "step");
  await expect(page.getByTestId(`authoring-section-${section}`)).toBeVisible();
}

/**
 * Opens a Lesson's editor in the curriculum step: its Section is opened and the Lesson made the
 * active one, which is the only Lesson whose video, files and live controls are on the screen.
 */
export async function openCurriculumLesson(page: Page, lessonID: string): Promise<void> {
  await openAuthoringSection(page, "CURRICULUM");
  const lesson = page.getByTestId(`lesson-${lessonID}`);
  if ((await lesson.count()) === 0) {
    // Its Section is closed: open the one that holds it.
    const sectionID = await page
      .locator(`[data-testid^="section-"][data-lesson-ids~="${lessonID}"]`)
      .first()
      .getAttribute("data-section-id");
    expect(sectionID, `no section holds lesson ${lessonID}`).toBeTruthy();
    await page.getByTestId(`section-toggle-${sectionID}`).click();
    await expect(page.getByTestId(`section-toggle-${sectionID}`)).toHaveAttribute("aria-current", "true");
  }
  const open = page.getByTestId(`lesson-open-${lessonID}`);
  await expect(open).toBeVisible();
  if ((await open.getAttribute("aria-expanded")) !== "true") await open.click();
  await expect(page.getByTestId(`lesson-editor-${lessonID}`)).toBeVisible();
}

/** Opens a Section of the curriculum in the explorer's middle pane, replacing whichever was open. */
export async function openCurriculumSection(page: Page, sectionID: string): Promise<void> {
  await openAuthoringSection(page, "CURRICULUM");
  const toggle = page.getByTestId(`section-toggle-${sectionID}`);
  await expect(toggle).toBeVisible();
  if ((await toggle.getAttribute("aria-current")) !== "true") await toggle.click();
  await expect(toggle).toHaveAttribute("aria-current", "true");
  await expect(page.getByTestId(`section-panel-${sectionID}`)).toBeVisible();
}

/**
 * Shows one tab of the active Lesson's inspector (D-119 item 13): Video, Notes & resources, Access
 * or More. The other tabs stay mounted but hidden, so their controls are not on the screen.
 */
export async function openLessonTab(
  page: Page,
  lessonID: string,
  tab: "video" | "notes" | "access" | "more",
): Promise<void> {
  const editor = page.getByTestId(`lesson-editor-${lessonID}`);
  await expect(editor).toBeVisible();
  const control = editor.getByTestId(`lesson-tab-${tab}`);
  await control.click();
  await expect(control).toHaveAttribute("aria-selected", "true");
}

/**
 * One element that only exists inside each step's panel. Only the active step's panel is in the
 * document, so an accessibility scan must visit each step; these anchors prove it did.
 */
export const AUTHORING_SECTION_CONTENT: Record<AuthoringSection, string> = {
  BASICS: "revision-form",
  DETAILS: "authoring-continue-DETAILS",
  PREVIEW: "course-thumbnail-authoring",
  CURRICULUM: "curriculum",
  PRICING: "course-pricing-editor",
  REVIEW: "submission-panel",
};

/**
 * Visits every builder step, asserts its panel is mounted, and runs `scan` on it. Returns the
 * anchors found, so a caller can report what was scanned rather than asserting a scan was "full".
 */
export async function forEachAuthoringStep(
  page: Page,
  scan: (section: AuthoringSection) => Promise<void>,
): Promise<string[]> {
  const mounted: string[] = [];
  for (const section of AUTHORING_SECTIONS) {
    await openAuthoringSection(page, section);
    const anchor = AUTHORING_SECTION_CONTENT[section];
    await expect(
      page.getByTestId(anchor),
      `${section} is not mounted, so nothing inside it can be scanned`,
    ).toBeVisible();
    mounted.push(anchor);
    await scan(section);
  }
  return mounted;
}

/**
 * Opens the editor of the first Lesson of the first Section — for journeys that build a course
 * with a single Lesson and identify it by position rather than by id.
 */
export async function openFirstCurriculumLesson(page: Page): Promise<void> {
  await openAuthoringSection(page, "CURRICULUM");
  const firstSection = page.locator('[data-testid^="section-toggle-"]').first();
  await expect(firstSection).toBeVisible();
  if ((await firstSection.getAttribute("aria-current")) !== "true") await firstSection.click();
  await expect(firstSection).toHaveAttribute("aria-current", "true");
  const firstLesson = page.locator('[data-testid^="lesson-open-"]').first();
  await expect(firstLesson).toBeVisible();
  if ((await firstLesson.getAttribute("aria-expanded")) !== "true") await firstLesson.click();
  await expect(page.locator('[data-testid^="lesson-editor-"]').first()).toBeVisible();
}

/**
 * Loads My courses afresh and opens the Course from its card. My courses is a directory of cards and
 * the builder is the Course's own page (D-119 item 13), so a test that used to reload the directory
 * and pick the Course again does exactly that: a full load, then the card.
 */
export async function reopenCourseFromDirectory(page: Page, courseID: string): Promise<void> {
  const locale = new URL(page.url()).pathname.split("/")[1] || "en";
  await page.goto(`/${locale}/instructor/courses`);
  await page.getByTestId(`owned-course-${courseID}`).click();
  await page.waitForURL(`**/instructor/courses/${courseID}**`);
}
