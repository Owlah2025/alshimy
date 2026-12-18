import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { forEachAuthoringStep } from "./authoring-sections";

/**
 * Instructor Authoring V2 — the disclosure workflow itself.
 *
 * Every other instructor suite asserts against the authoring *panels* and opens all five
 * disclosures first (`authoring-sections.ts`). This is the one that asserts the disclosures, so it
 * opens nothing by hand.
 *
 * The properties under test are the ones the pattern can get wrong:
 *
 *   - it arrives closed on what is finished and open on what is not,
 *   - a finished part can still be reopened, because this is not a wizard,
 *   - a closed part still says how much is outstanding inside it,
 *   - it moves only on an explicit progression, never on typing or focus,
 *   - and it says whether what is on screen has actually been saved.
 *
 * The payloads are shaped strictly to the owned-Course contract, so nothing here can pass by
 * leaning on data the server never sends.
 */

const COURSE_ID = "b1b1b1b1-1111-4111-8111-111111111111";
const REVISION_ID = "c2c2c2c2-2222-4222-8222-222222222222";
const SECTION_ID = "d3d3d3d3-3333-4333-8333-333333333333";
const LESSON_ID = "e4e4e4e4-4444-4444-8444-444444444444";
const ASSET_ID = "f5f5f5f5-5555-4555-8555-555555555555";
const INSTITUTION_ID = "a6a6a6a6-6666-4666-8666-666666666666";
const SUBJECT_ID = "b7b7b7b7-7777-4777-8777-777777777777";

type Shape = "EMPTY" | "SECTION_ONLY" | "COMPLETE";

function sections(shape: Shape) {
  if (shape === "EMPTY") return [];
  const lessons =
    shape === "COMPLETE"
      ? [
          {
            id: LESSON_ID,
            title_ar: "الروابط التساهمية",
            title_en: "Covalent bonding",
            position: 1,
            video_asset_version_id: ASSET_ID,
            files: [],
          },
        ]
      : [];
  return [
    {
      id: SECTION_ID,
      title_ar: "أساسيات الكيمياء العضوية",
      title_en: "Foundations of organic chemistry",
      position: 1,
      lessons,
    },
  ];
}

function course(options: { shape?: Shape; preview?: boolean; priced?: boolean } = {}) {
  const { shape = "COMPLETE", preview = true, priced = true } = options;
  return {
    id: COURSE_ID,
    owner_account_id: "owner-1",
    lifecycle: "DRAFT",
    classification_model: "ACADEMIC_CATALOG",
    institution_id: INSTITUTION_ID,
    subject_id: SUBJECT_ID,
    academic_context: {
      institution_name_ar: "جامعة الكويت",
      institution_name_en: "Kuwait University",
      subject: {
        official_code: "CHEM 201",
        title_ar: "الكيمياء العضوية",
        title_en: "Organic Chemistry",
        owning_unit_name_ar: "قسم الكيمياء",
        owning_unit_name_en: "Department of Chemistry",
      },
    },
    // D-119 item 3: publication requires the Instructor's own full-course price.
    price_minor_units: priced ? 25000 : null,
    editable_revision: {
      id: REVISION_ID,
      course_id: COURSE_ID,
      state: "DRAFT",
      revision_number: 1,
      title_ar: "الكيمياء العضوية للسنة الثانية",
      title_en: "Organic Chemistry for second year",
      description_ar: "مقرر يغطي أساسيات الكيمياء العضوية.",
      description_en: "A course covering the foundations of organic chemistry.",
      ...(preview ? { preview_asset_version_id: ASSET_ID } : {}),
      sections: sections(shape),
    },
  };
}

async function serveStudio(page: Page, payload: ReturnType<typeof course>) {
  await page.route("**/api/v1/session/bootstrap", (route) =>
    route.fulfill({ json: { csrf_token: "csrf-token" } }),
  );
  await page.route("**/api/v1/session", (route) =>
    route.fulfill({
      json: {
        status: "ACTIVE",
        role: "INSTRUCTOR",
        display_name: "Fahd Al-Mutairi",
        csrf_token: "csrf-token",
        idle_expires_at: new Date(Date.now() + 3_600_000).toISOString(),
        absolute_expires_at: new Date(Date.now() + 28_800_000).toISOString(),
      },
    }),
  );
  await page.route("**/api/v1/courses", (route) => route.fulfill({ json: [payload] }));
  await page.route(`**/api/v1/courses/${COURSE_ID}`, (route) => route.fulfill({ json: payload }));
  await page.route("**/api/v1/authoring/academic/institutions", (route) =>
    route.fulfill({
      json: [{ id: INSTITUTION_ID, name_ar: "جامعة الكويت", name_en: "Kuwait University" }],
    }),
  );
  await page.route("**/api/v1/authoring/academic/institutions/*/subjects/*", (route) =>
    route.fulfill({
      json: {
        id: SUBJECT_ID,
        official_code: "CHEM 201",
        title_ar: "الكيمياء العضوية",
        title_en: "Organic Chemistry",
        programs: [
          { program_id: "program-1", name_ar: "كيمياء", name_en: "Chemistry", recommended_level: 2 },
        ],
      },
    }),
  );
  await page.route("**/api/v1/authoring/academic/subject-requests**", (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route("**/api/v1/taxonomy/terms**", (route) => route.fulfill({ json: [] }));
}

async function openStudio(page: Page, locale: "ar" | "en" = "en") {
  await page.addInitScript((selected) => {
    window.localStorage.setItem("gradex.locale", selected as string);
  }, locale);
  // My courses is a directory of cards; the builder is the course's own page (D-119 item 13).
  await page.goto(`/${locale}/instructor/courses`);
  await page.getByTestId(`owned-course-${COURSE_ID}`).click();
  await page.waitForURL(`**/instructor/courses/${COURSE_ID}**`);
  await expect(page.getByTestId("authoring-workflow")).toBeVisible();
}

const step = (page: Page, section: string) => page.getByTestId(`authoring-toggle-${section}`);

async function active(page: Page, section: string): Promise<boolean> {
  return (await step(page, section).getAttribute("aria-current")) === "step";
}

const ALL_STEPS = ["BASICS", "DETAILS", "PREVIEW", "CURRICULUM", "PRICING", "REVIEW"];

/** The work steps; publish reports on them and is never counted as one. */
const WORK_STEPS = ["BASICS", "DETAILS", "PREVIEW", "CURRICULUM", "PRICING"];

/**
 * The work steps that need nothing from the instructor, read from each step's state in the
 * stepper. INCOMPLETE and ATTENTION are the only states the instructor has to resolve.
 */
async function settledSteps(page: Page): Promise<string[]> {
  const settled: string[] = [];
  for (const key of WORK_STEPS) {
    const state = await step(page, key).getAttribute("data-state-name");
    expect(state, `${key} has no state`).toBeTruthy();
    if (state !== "INCOMPLETE" && state !== "ATTENTION") settled.push(key);
  }
  return settled;
}

/* ------------------------------------------------------------------- arrival */

test.describe("arriving at the builder", () => {
  test("one step is active: the first one the instructor still has to act on", async ({ page }) => {
    // Titles, subject, price and preview are all present; the curriculum has a section with no lesson.
    await serveStudio(page, course({ shape: "SECTION_ONLY" }));
    await openStudio(page);

    for (const section of ALL_STEPS) {
      expect(await active(page, section), section).toBe(section === "CURRICULUM");
    }
    // Only the active step's panel is in the document.
    await expect(page.getByTestId("curriculum")).toBeVisible();
    await expect(page.getByTestId("revision-form")).toHaveCount(0);
    await expect(page.getByTestId("course-pricing-editor")).toHaveCount(0);
  });

  test("a course with nothing outstanding opens on publish", async ({ page }) => {
    await serveStudio(page, course({ shape: "COMPLETE" }));
    await openStudio(page);

    expect(await active(page, "REVIEW")).toBe(true);
    await expect(page.getByTestId("submission-panel")).toBeVisible();
    await expect.poll(() => settledSteps(page)).toEqual(WORK_STEPS);
  });

  test("a missing price makes pricing the step to act on", async ({ page }) => {
    await serveStudio(page, course({ shape: "COMPLETE", priced: false }));
    await openStudio(page);

    expect(await active(page, "PRICING")).toBe(true);
    await expect(page.getByTestId("course-pricing-editor")).toBeVisible();
    await expect(page.getByTestId("authoring-subline-PRICING")).toContainText("Outstanding: 1");
  });

  test("the stepper says which steps are finished and which one needs the instructor", async ({ page }) => {
    await serveStudio(page, course({ shape: "EMPTY", preview: false }));
    await openStudio(page);

    // Basics, university/subject, the optional media and pricing are settled; only the empty
    // curriculum needs the instructor. The media step counts because the server asks for nothing.
    await expect.poll(() => settledSteps(page)).toEqual(["BASICS", "DETAILS", "PREVIEW", "PRICING"]);
    await expect(step(page, "CURRICULUM")).toHaveAttribute("data-state-name", "INCOMPLETE");
    // The state is said in words in each step's accessible name, never by colour alone.
    await expect(step(page, "CURRICULUM")).toHaveAccessibleName(/needs attention/);
    await expect(step(page, "BASICS")).toHaveAccessibleName(/complete/);
    // One strip of six steps, nothing else inside it.
    await expect(page.getByTestId("authoring-steps").locator("button, a")).toHaveCount(ALL_STEPS.length);
  });

  test("a deep link opens the step it names", async ({ page }) => {
    await serveStudio(page, course({ shape: "SECTION_ONLY" }));
    await page.addInitScript(() => window.localStorage.setItem("gradex.locale", "en"));
    await page.goto(`/en/instructor/courses/${COURSE_ID}?step=pricing`);
    await expect(page.getByTestId("authoring-workflow")).toBeVisible();
    expect(await active(page, "PRICING")).toBe(true);
    await expect(page.getByTestId("course-pricing-editor")).toBeVisible();

    // An unknown step is ignored: the builder opens where the work continues.
    await page.goto(`/en/instructor/courses/${COURSE_ID}?step=nonsense`);
    await expect(page.getByTestId("authoring-workflow")).toBeVisible();
    expect(await active(page, "CURRICULUM")).toBe(true);
  });
});

/* -------------------------------------------------------------- not locked */

test.describe("the builder guides rather than locks", () => {
  test("any step can be chosen directly, and the address follows it", async ({ page }) => {
    await serveStudio(page, course({ shape: "SECTION_ONLY" }));
    await openStudio(page);

    await step(page, "BASICS").click();
    expect(await active(page, "BASICS")).toBe(true);
    expect(await active(page, "CURRICULUM")).toBe(false);
    await expect(page.getByTestId("revision-title-en")).toHaveValue(
      "Organic Chemistry for second year",
    );
    await expect(page.getByTestId("curriculum")).toHaveCount(0);
    await expect(page).toHaveURL(/[?&]step=basics(&|$)/);

    // A reload keeps the step.
    await page.reload();
    await expect(page.getByTestId("authoring-workflow")).toBeVisible();
    expect(await active(page, "BASICS")).toBe(true);
  });

  test("no step is disabled, whatever its state", async ({ page }) => {
    await serveStudio(page, course({ shape: "EMPTY", preview: false, priced: false }));
    await openStudio(page);

    for (const section of ALL_STEPS) {
      await expect(step(page, section)).toBeEnabled();
    }
  });

  test("previous and next walk the steps in order", async ({ page }) => {
    await serveStudio(page, course({ shape: "SECTION_ONLY" }));
    await openStudio(page);

    await step(page, "BASICS").click();
    await expect(page.getByTestId("authoring-previous")).toHaveCount(0);
    await expect(page.getByTestId("authoring-next")).toContainText("University and subject");
    await page.getByTestId("authoring-next").click();
    expect(await active(page, "DETAILS")).toBe(true);
    await page.getByTestId("authoring-previous").click();
    expect(await active(page, "BASICS")).toBe(true);

    await step(page, "REVIEW").click();
    await expect(page.getByTestId("authoring-next")).toHaveCount(0);
    await page.getByTestId("authoring-previous").click();
    expect(await active(page, "PRICING")).toBe(true);
  });
});

/* ------------------------------------------------------- outstanding is visible */

test("a step that is not active still says how much is outstanding inside it", async ({ page }) => {
  await serveStudio(page, course({ shape: "SECTION_ONLY", preview: false }));
  await openStudio(page);

  // The curriculum is the first step the instructor must act on, so that is where the builder
  // opened. Optional media with nothing attached is not a step to act on.
  expect(await active(page, "CURRICULUM")).toBe(true);
  expect(await active(page, "PREVIEW")).toBe(false);

  const curriculum = page.getByTestId("authoring-subline-CURRICULUM");
  await expect(curriculum).toContainText("Sections: 1");
  await expect(curriculum).toContainText("Lessons: 0");
  await expect(curriculum).toContainText("Outstanding: 2");

  await expect(page.getByTestId("authoring-subline-BASICS")).toContainText("Finished");
  await expect(page.getByTestId("authoring-subline-PREVIEW")).toContainText("Optional");
  await expect(page.getByTestId("authoring-subline-PREVIEW")).not.toContainText("Not finished");
});

/**
 * D-101a — the server validates a cover and a public preview only when one is attached
 * (`backend/internal/catalog/validation.go`), so a course carrying neither is publishable.
 */
test("a publishable course with no optional media is finished and points at publish", async ({
  page,
}) => {
  await serveStudio(page, course({ shape: "COMPLETE", preview: false }));
  await openStudio(page);

  await expect.poll(() => settledSteps(page)).toEqual(WORK_STEPS);

  expect(await active(page, "REVIEW")).toBe(true);
  await expect(page.getByTestId("submission-panel")).toHaveAttribute(
    "data-submission-ready",
    "true",
  );

  // And the media step is still there to be chosen and used at any time.
  await expect(step(page, "PREVIEW")).toBeEnabled();
  await step(page, "PREVIEW").click();
  await expect(page.getByTestId("course-thumbnail-authoring")).toBeVisible();
});

/* -------------------------------------------------------------- progression */

test.describe("progression", () => {
  test("Continue leaves the step and opens the next outstanding one", async ({ page }) => {
    await serveStudio(page, course({ shape: "SECTION_ONLY", preview: false }));
    await openStudio(page);

    expect(await active(page, "CURRICULUM")).toBe(true);
    await page.getByTestId("authoring-continue-CURRICULUM").click();

    expect(await active(page, "CURRICULUM")).toBe(false);
    expect(await active(page, "REVIEW")).toBe(true);
    // The chosen step takes the focus with it.
    await expect(page.locator("#authoring-step-title")).toBeFocused();
  });

  test("Continue steps over optional media rather than into it", async ({ page }) => {
    await serveStudio(page, course({ shape: "COMPLETE", preview: false }));
    await openStudio(page);

    await step(page, "DETAILS").click();
    await page.getByTestId("authoring-continue-DETAILS").click();

    expect(await active(page, "PREVIEW")).toBe(false);
    expect(await active(page, "REVIEW")).toBe(true);
  });

  test("typing does not move anything; only an accepted save does", async ({ page }) => {
    let patched = 0;
    await serveStudio(page, course({ shape: "COMPLETE" }));
    await page.route(`**/api/v1/courses/${COURSE_ID}/revisions/${REVISION_ID}`, async (route) => {
      patched += 1;
      await route.fulfill({ json: course({ shape: "COMPLETE" }).editable_revision });
    });
    await openStudio(page);

    await step(page, "BASICS").click();
    expect(await active(page, "BASICS")).toBe(true);

    const title = page.getByTestId("revision-title-en");
    await title.fill("Organic Chemistry, revised");
    // Leaving the field is not progress.
    await page.getByTestId("revision-title-ar").click();
    expect(await active(page, "BASICS")).toBe(true);
    await expect(page.getByTestId("authoring-save-state")).toHaveAttribute(
      "data-save-state",
      "UNSAVED",
    );

    await page.getByTestId("save-revision").click();
    await expect(page.getByTestId("authoring-notice")).toContainText("Course details saved");
    expect(patched).toBe(1);

    // The save was accepted, so — and only so — the builder moves on.
    await expect(step(page, "BASICS")).not.toHaveAttribute("aria-current", "step");
    expect(await active(page, "REVIEW")).toBe(true);
  });

  test("a refused save neither claims success nor moves the builder", async ({ page }) => {
    await serveStudio(page, course({ shape: "COMPLETE" }));
    await page.route(`**/api/v1/courses/${COURSE_ID}/revisions/${REVISION_ID}`, (route) =>
      route.fulfill({
        status: 500,
        contentType: "application/problem+json",
        json: { type: "about:blank", title: "Server error", status: 500 },
      }),
    );
    await openStudio(page);

    await step(page, "BASICS").click();
    await page.getByTestId("revision-title-en").fill("Organic Chemistry, revised");
    await page.getByTestId("save-revision").click();

    await expect(page.getByTestId("authoring-save-state")).toHaveAttribute(
      "data-save-state",
      "FAILED",
    );
    await expect(page.getByTestId("authoring-save-state")).not.toContainText("Saved");
    expect(await active(page, "BASICS")).toBe(true);
  });
});

/* ------------------------------------------------------------ curriculum focus */

test("the curriculum keeps one section open and one lesson active", async ({ page }) => {
  await serveStudio(page, course({ shape: "COMPLETE" }));
  await openStudio(page);
  await step(page, "CURRICULUM").click();

  const sectionToggles = page.locator('[data-testid^="section-toggle-"]');
  // Exactly one section is open: the first, shown in the explorer's middle pane.
  await expect(sectionToggles.first()).toHaveAttribute("aria-current", "true");
  await expect(page.locator('[data-testid^="section-toggle-"][aria-current="true"]')).toHaveCount(1);
  await expect(page.locator('[data-testid^="section-panel-"]')).toHaveCount(1);
  const lessonButtons = page.locator('[data-testid^="lesson-open-"]');
  await expect(lessonButtons.first()).toBeVisible();
  // No lesson editor is open until a lesson is chosen.
  await expect(page.locator('[data-testid^="lesson-editor-"]')).toHaveCount(0);
  await lessonButtons.first().click();
  await expect(page.locator('[data-testid^="lesson-editor-"]')).toHaveCount(1);
  await expect(page).toHaveURL(/[?&]lesson=/);
  // Choosing it again closes it.
  await lessonButtons.first().click();
  await expect(page.locator('[data-testid^="lesson-editor-"]')).toHaveCount(0);
});

for (const [name, width, height] of [
  ["tablet", 1024, 768],
  ["phone", 390, 844],
] as const) {
  test(`on a ${name}, opening a lesson brings its inspector into view and moves focus to it`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await serveStudio(page, course({ shape: "COMPLETE" }));
    await openStudio(page);
    await step(page, "CURRICULUM").click();

    // Below the three-pane width the inspector sits under the lesson list, out of sight.
    const lesson = page.locator('[data-testid^="lesson-open-"]').first();
    const lessonID = (await lesson.getAttribute("data-testid"))!.replace("lesson-open-", "");
    await lesson.click();
    const title = page.locator(`#lesson-editor-title-${lessonID}`);
    await expect(title).toBeFocused();
    await expect(title).toBeInViewport();
    // Nothing the Instructor now reaches sits under the sticky foot, once the (smooth) scroll settles.
    const foot = page.getByTestId("builder-foot");
    await expect
      .poll(async () => {
        const titleBox = (await title.boundingBox())!;
        const footBox = (await foot.boundingBox())!;
        return footBox.y - (titleBox.y + titleBox.height);
      })
      .toBeGreaterThanOrEqual(0);
  });
}

test("on a wide screen, opening a lesson leaves focus on the lesson list", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await serveStudio(page, course({ shape: "COMPLETE" }));
  await openStudio(page);
  await step(page, "CURRICULUM").click();
  const lesson = page.locator('[data-testid^="lesson-open-"]').first();
  await lesson.click();
  // The inspector is already beside the list; focus is not taken from where the Instructor is.
  await expect(lesson).toBeFocused();
});

/* ------------------------------------------------------------------- Arabic */

test.describe("Arabic", () => {
  test("the builder reads right to left and overflows nowhere", async ({ page }) => {
    await serveStudio(page, course({ shape: "SECTION_ONLY", preview: false }));
    await openStudio(page, "ar");

    await expect(page.locator("html")).toHaveAttribute("dir", "rtl");
    await expect(step(page, "CURRICULUM")).toContainText("المنهج");
    await expect(page.getByTestId("authoring-subline-BASICS")).toContainText("مكتمل");

    // The step list starts at the reading edge, which in Arabic is the right.
    const first = await step(page, "BASICS").boundingBox();
    const last = await step(page, "PREVIEW").boundingBox();
    expect(first).not.toBeNull();
    expect(last).not.toBeNull();
    expect(first!.x).toBeGreaterThan(last!.x);

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow, "the Arabic builder scrolls sideways").toBeLessThanOrEqual(1);
  });
});

/* --------------------------------------------------------------- responsive */

for (const [name, width, height] of [
  ["desktop", 1440, 900],
  ["laptop", 1024, 768],
  ["tablet", 768, 1024],
  ["phone", 390, 844],
] as const) {
  for (const locale of ["en", "ar"] as const) {
    test(`the builder fits ${name} in ${locale}`, async ({ page }) => {
      await page.setViewportSize({ width, height });
      await serveStudio(page, course({ shape: "SECTION_ONLY" }));
      await openStudio(page, locale);

      await expect(page.getByTestId("authoring-steps")).toBeVisible();
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      );
      expect(overflow, `${name}/${locale} scrolls sideways`).toBeLessThanOrEqual(1);
    });
  }
}

/* ------------------------------------------------------------ accessibility */

test.describe("accessibility", () => {
  test("each step is a real, named, keyboard-operable control", async ({ page }) => {
    await serveStudio(page, course({ shape: "SECTION_ONLY" }));
    await openStudio(page);

    const basics = step(page, "BASICS");
    await expect(basics).not.toHaveAttribute("aria-current", "step");
    await basics.focus();
    await expect(basics).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(basics).toHaveAttribute("aria-current", "step");
    await expect(page.getByRole("heading", { name: "Course basics", exact: true })).toHaveCount(1);
    await expect(page.getByRole("navigation", { name: "Course builder steps" })).toBeVisible();
  });

  test("every step has no axe violations in either language", async ({ page }, testInfo) => {
    for (const locale of ["en", "ar"] as const) {
      await serveStudio(page, course({ shape: "SECTION_ONLY" }));
      await openStudio(page, locale);
      // Only the active step is in the document, so every step is visited and scanned, and the
      // anchors found are attached as evidence of what was actually scanned.
      const violations: string[] = [];
      const mounted = await forEachAuthoringStep(page, async (section) => {
        const results = await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
          .analyze();
        violations.push(
          ...results.violations.map((violation) => `${locale}/${section}: ${violation.id} ${JSON.stringify(violation.nodes.map((node) => node.target))}`),
        );
      });
      testInfo.annotations.push({
        type: "axe-scope",
        description: `${locale}: scanned builder steps — ${mounted.join(", ")}`,
      });
      expect(violations).toEqual([]);
    }
  });
});
