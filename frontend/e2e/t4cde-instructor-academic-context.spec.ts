import {
  test,
  expect,
  request as playwrightRequest,
  type APIRequestContext,
  type Browser,
  type BrowserContext,
  type Page,
} from "@playwright/test";
import { issueRotatingSession } from "./rotating-students";
import { frontendOrigin } from "../src/lib/api/e2e-ports";
import { openAuthoringSection, reopenCourseFromDirectory } from "./authoring-sections";
import { seedReadyVideoForCourse } from "./ready-media";

const INSTRUCTOR = { email: "instructor@example.test", accountID: "a0000000-0000-0000-0000-000000000003" };
const ADMIN = { email: "admin@example.test", accountID: "a0000000-0000-0000-0000-000000000000" };
const MANIFEST = "kuwait-university-launch-v1";
const ANY_INSTITUTION = "00000000-0000-0000-0000-000000000000";
const LAUNCH_UNIVERSITY = "Kuwait University";
const SHARED_SUBJECT_CODE = "0418-320";
const ALT_SUBJECT_CODE = "0418-321";
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

type Session = ReturnType<typeof issueRotatingSession>;
type Account = typeof INSTRUCTOR | typeof ADMIN;

async function signIn(context: BrowserContext, account: Account): Promise<Session> {
  const session = issueRotatingSession(account);
  const origin = new URL(frontendOrigin());
  await context.addInitScript(() => window.localStorage.setItem("gradex.locale", "en"));
  await context.addCookies([{
    name: session.cookie_name,
    value: session.cookie_value,
    domain: origin.hostname,
    path: "/",
    httpOnly: true,
    secure: true,
    sameSite: "Strict",
  }]);
  return session;
}

async function apiFor(session: Session): Promise<APIRequestContext> {
  return playwrightRequest.newContext({
    baseURL: frontendOrigin(),
    extraHTTPHeaders: {
      Accept: "application/json, application/problem+json",
      Origin: frontendOrigin(),
      Cookie: `${session.cookie_name}=${session.cookie_value}`,
      "X-CSRF-Token": session.csrf_token,
    },
  });
}

async function ensureLaunchCatalog(): Promise<void> {
  const admin = await apiFor(issueRotatingSession(ADMIN));
  const response = await admin.post(`/api/v1/admin/academic/institutions/${ANY_INSTITUTION}/import`, {
    data: { manifest: MANIFEST, mode: "apply" },
  });
  expect(response.status(), await response.text()).toBe(200);
  await admin.dispose();
}

async function openStudio(page: Page): Promise<void> {
  await page.goto("/en/instructor/courses");
  await expect(page.locator("h1")).toContainText("My courses");
}

async function chooseSubject(page: Page, code: string, prefix = "new-course"): Promise<void> {
  const university = page.getByTestId(`${prefix}-institution`);
  await expect(university).toBeVisible();
  await university.selectOption({ label: LAUNCH_UNIVERSITY });
  await page.getByTestId(`${prefix}-subject-search`).fill(code);
  const result = page.getByTestId(`${prefix}-subject-result`).first();
  await expect(result).toBeVisible({ timeout: 15_000 });
  await result.click();
}

async function createAcademicCourse(page: Page, title: string): Promise<{ courseID: string; revisionID: string }> {
  await page.getByTestId("toggle-new-course").click();
  await chooseSubject(page, SHARED_SUBJECT_CODE);
  await expect(page.getByTestId("new-course-audience")).toContainText("Computer Science");
  await expect(page.getByTestId("new-course-audience")).toContainText("Cybersecurity");
  await page.getByTestId("new-course-title-ar").fill("كورس سياق أكاديمي");
  await page.getByTestId("new-course-title-en").fill(title);
  await page.getByTestId("new-course-description-ar").fill("وصف أكاديمي");
  await page.getByTestId("new-course-description-en").fill("Academic context journey");
  await page.getByTestId("create-course").click();
  await expect(page.getByTestId("authoring-notice")).toContainText("Course created");
  await openAuthoringSection(page, "DETAILS");
  const selected = page.getByTestId("selected-course-context");
  const courseID = (await selected.getAttribute("data-course-id"))!;
  const revisionID = (await selected.getAttribute("data-revision-id"))!;
  expect(courseID).toMatch(UUID_PATTERN);
  expect(revisionID).toMatch(UUID_PATTERN);
  await expect(page.locator("body")).not.toContainText(courseID);
  await expect(page.locator("body")).not.toContainText(revisionID);
  return { courseID, revisionID };
}

async function makeRevisionPublishable(
  instructor: APIRequestContext,
  courseID: string,
  revisionID: string,
): Promise<void> {
  const sectionResponse = await instructor.post(`/api/v1/courses/${courseID}/revisions/${revisionID}/sections`, {
    data: { title_ar: "قسم", title_en: "Academic Section" },
  });
  expect(sectionResponse.status(), await sectionResponse.text()).toBe(201);
  const section = await sectionResponse.json() as { id: string };
  const lessonResponse = await instructor.post(
    `/api/v1/courses/${courseID}/revisions/${revisionID}/sections/${section.id}/lessons`,
    { data: { title_ar: "درس", title_en: "Academic Lesson" } },
  );
  expect(lessonResponse.status(), await lessonResponse.text()).toBe(201);
  const lesson = await lessonResponse.json() as { id: string };
  const readyAssetVersionID = seedReadyVideoForCourse(courseID, INSTRUCTOR.accountID);
  const videoResponse = await instructor.put(
    `/api/v1/courses/${courseID}/revisions/${revisionID}/lessons/${lesson.id}/video`,
    { data: { video_asset_version_id: readyAssetVersionID } },
  );
  expect(videoResponse.status(), await videoResponse.text()).toBe(200);
}

/**
 * D-119: the Instructor prices and publishes the course; no administrator approves it first.
 */
async function priceCourse(instructor: APIRequestContext, courseID: string): Promise<void> {
  const priced = await instructor.put(`/api/v1/courses/${courseID}/price`, { data: { price_minor_units: 25000, reason: "" } });
  expect(priced.status(), await priced.text()).toBe(200);
}

/** Administrators review after the fact: the event waits in the Activity Center, named. */
async function expectNeedsAttention(browser: Browser, courseTitle: string, actionLabel: string): Promise<void> {
  const context = await browser.newContext({ locale: "en-US", viewport: { width: 1440, height: 900 } });
  await signIn(context, ADMIN);
  const page = await context.newPage();
  await page.goto("/en/admin/audit");
  // The review chips narrow the list at once (V3 prototype screen 36).
  const needsAttention = page.getByTestId("admin-audit-review-NEEDS_ATTENTION");
  await needsAttention.click();
  await expect(needsAttention).toHaveAttribute("aria-pressed", "true");
  const row = page
    .locator("table tbody tr")
    .filter({ has: page.getByTestId("admin-audit-course").filter({ hasText: courseTitle }) })
    .filter({ hasText: actionLabel })
    .first();
  await expect(row).toBeVisible({ timeout: 15_000 });
  await expect(row).toContainText("Needs attention");
  await context.close();
}

/**
 * D-119 replaced the Subject request queue: an Instructor who cannot find their Subject adds it
 * and uses it at once. Returns what the picker reported after the add.
 */
async function createCourseWithAddedSubject(
  page: Page,
  title: string,
  subject: { code: string; titleEn: string },
): Promise<{ courseID: string; notice: string | null }> {
  await page.getByTestId("toggle-new-course").click();
  await page.getByTestId("new-course-institution").selectOption({ label: LAUNCH_UNIVERSITY });
  await page.getByTestId("new-course-subject-search").fill(`missing-${Date.now()}`);
  await expect(page.getByTestId("new-course-subject-empty")).toBeVisible({ timeout: 15_000 });
  await page.getByTestId("new-course-add-subject").click();
  const form = page.getByTestId("new-course-add-subject-form");
  await form.getByLabel("Subject name (Arabic)").fill("مادة أضافها المدرس");
  await form.getByLabel("Subject name (English)").fill(subject.titleEn);
  await form.getByLabel("Official course code (optional)").fill(subject.code);
  await form.getByRole("button", { name: "Add subject" }).click();
  await expect(form).toHaveCount(0);
  await expect(page.getByTestId("new-course-selected-subject")).toBeVisible();
  const error = page.getByTestId("new-course-academic-error");
  const notice = (await error.count()) > 0 ? await error.innerText() : null;
  await page.getByTestId("new-course-title-ar").fill("مقرر بمادة مضافة");
  await page.getByTestId("new-course-title-en").fill(title);
  await page.getByTestId("new-course-description-ar").fill("وصف");
  await page.getByTestId("new-course-description-en").fill("Uses a subject the instructor added");
  await page.getByTestId("create-course").click();
  await expect(page.getByTestId("authoring-notice")).toContainText("Course created");
  await openAuthoringSection(page, "DETAILS");
  const courseID = (await page.getByTestId("selected-course-context").getAttribute("data-course-id"))!;
  expect(courseID).toMatch(UUID_PATTERN);
  return { courseID, notice };
}

test.describe("T4-C/D/E Instructor Academic Context", () => {
  test.setTimeout(180_000);

  test.beforeAll(async () => {
    await ensureLaunchCatalog();
  });

  test("C1-C5 and E: audience follows candidate/live semantics and the Academic Course publishes publicly", async ({ browser }) => {
    const instructorContext = await browser.newContext({ locale: "en-US" });
    const instructorSession = await signIn(instructorContext, INSTRUCTOR);
    const instructorAPI = await apiFor(instructorSession);
    const page = await instructorContext.newPage();
    await openStudio(page);

    const title = `T4 Academic Lifecycle ${Date.now()}`;
    const { courseID, revisionID } = await createAcademicCourse(page, title);
    const originalSubject = SHARED_SUBJECT_CODE;

    // C1/C2 — automatic inference, then an explicit valid subset.
    await expect(page.getByTestId("academic-course-audience-mode")).toContainText("Programs that see this course");
    await page.getByTestId("academic-course-customize-audience").click();
    const options = page.getByTestId("academic-course-audience-option");
    expect(await options.count()).toBeGreaterThan(1);
    for (let index = 2; index < await options.count(); index += 1) {
      await options.nth(index).uncheck();
    }
    await page.getByTestId("academic-course-save-audience").click();
    await expect(page.getByTestId("academic-course-audience-mode")).toContainText("Chosen programs");

    const detailResponse = await instructorAPI.get(`/api/v1/courses/${courseID}`);
    expect(detailResponse.status()).toBe(200);
    const customized = await detailResponse.json() as any;
    expect(customized.editable_revision.audience.mode).toBe("CUSTOMIZED");
    expect(customized.editable_revision.audience.programs).toHaveLength(2);

    // C5 — a same-Institution but unmapped Program is refused by the server.
    const adminAPI = await apiFor(issueRotatingSession(ADMIN));
    const institutions = await (await adminAPI.get("/api/v1/admin/academic/institutions")).json() as Array<{ id: string; name_en: string }>;
    const institutionID = institutions.find((item) => item.name_en === LAUNCH_UNIVERSITY)!.id;
    const unrelatedResponse = await adminAPI.post(`/api/v1/admin/academic/institutions/${institutionID}/programs`, {
      data: {
        slug: `t4-unrelated-${Date.now()}`,
        name_ar: "تخصص غير مرتبط", name_en: `Unrelated T4 Program ${Date.now()}`, degree_kind: "BSC",
      },
    });
    expect(unrelatedResponse.status(), await unrelatedResponse.text()).toBe(201);
    const unrelatedProgram = await unrelatedResponse.json() as { id: string };
    const tamper = await instructorAPI.put(`/api/v1/courses/${courseID}/revisions/${revisionID}/audience`, {
      data: { program_ids: [unrelatedProgram.id] },
    });
    expect(tamper.status()).toBe(422);

    await makeRevisionPublishable(instructorAPI, courseID, revisionID);
    await priceCourse(instructorAPI, courseID);
    await reopenCourseFromDirectory(page, courseID);
    await openAuthoringSection(page, "REVIEW");
    await expect(page.getByTestId("submission-panel")).toHaveAttribute("data-publication-mode", "FIRST_PUBLICATION");
    await page.getByTestId("submit-for-review").click();
    await page.getByTestId("submit-confirm").getByTestId("confirm-accept").click();
    await expect(page.getByTestId("authoring-notice")).toContainText("Published. Your course is now in the catalogue.");
    // The first publication is reviewed afterwards, not approved first.
    await expectNeedsAttention(browser, title, "Published");

    let owned = await (await instructorAPI.get(`/api/v1/courses/${courseID}`)).json() as any;
    expect(owned.live_revision.audience.mode).toBe("CUSTOMIZED");
    expect(owned.live_revision.audience.programs).toHaveLength(2);
    const liveRevision1 = owned.live_revision.id;
    expect(owned.academic_context.subject.official_code).toBe(originalSubject);

    // Public compatibility and q search by normalized Subject code.
    const publicAPI = await playwrightRequest.newContext({ baseURL: frontendOrigin() });
    const publicSearch = await publicAPI.get("/api/v1/catalog/courses?q=0418320", { headers: { "Accept-Language": "en" } });
    expect(publicSearch.status()).toBe(200);
    const searchBody = await publicSearch.json() as { items: Array<any> };
    const publicCourse = searchBody.items.find((item) => item.id === courseID);
    expect(publicCourse?.university?.label).toBe(LAUNCH_UNIVERSITY);
    expect(publicCourse?.subject?.code).toBe(originalSubject);
    const publicPage = await browser.newPage();
    await publicPage.goto(`/en/catalog/${publicCourse.slug}`);
    await expect(publicPage.locator("body")).toContainText(LAUNCH_UNIVERSITY);
    await expect(publicPage.locator("body")).toContainText(originalSubject);
    await expect(publicPage.getByTestId("purchase-request-open")).toBeVisible();
    await publicPage.close();
    await publicAPI.dispose();

    // C3 — candidate clones two targets; edit to one while live R1 stays two.
    await reopenCourseFromDirectory(page, courseID);
    await page.getByTestId("start-revision").click();
    await openAuthoringSection(page, "DETAILS");
    await expect(page.getByTestId("academic-course-audience-mode")).toContainText("Chosen programs");
    await page.getByTestId("academic-course-edit-audience").click();
    const checked = page.locator('[data-testid="academic-course-audience-option"]:checked');
    await expect(checked).toHaveCount(2);
    await checked.nth(1).uncheck();
    await page.getByTestId("academic-course-save-audience").click();
    owned = await (await instructorAPI.get(`/api/v1/courses/${courseID}`)).json() as any;
    expect(owned.live_revision.id).toBe(liveRevision1);
    expect(owned.live_revision.audience.programs).toHaveLength(2);
    expect(owned.editable_revision.audience.programs).toHaveLength(1);
    // D-097: this Course has already published, so the Instructor publishes the
    // revision themselves. The control is the same one; the act it performs is
    // the one the server accepts for a Course with publication history.
    await openAuthoringSection(page, "REVIEW");
    await expect(page.getByTestId("submission-panel")).toHaveAttribute(
      "data-publication-mode",
      "SUBSEQUENT_PUBLICATION",
    );
    await page.getByTestId("submit-for-review").click();
    await page.getByTestId("submit-confirm").getByTestId("confirm-accept").click();
    await expect(page.getByTestId("authoring-notice")).toContainText("Changes published.");
    owned = await (await instructorAPI.get(`/api/v1/courses/${courseID}`)).json() as any;
    expect(owned.live_revision.audience.programs).toHaveLength(1);
    expect(owned.academic_context.subject.official_code).toBe(originalSubject);

    // C4 — a later candidate resets to zero rows and immediately re-enters
    // automatic inference without mutating the live one-target revision.
    await reopenCourseFromDirectory(page, courseID);
    await page.getByTestId("start-revision").click();
    await openAuthoringSection(page, "DETAILS");
    await page.getByTestId("academic-course-use-automatic-audience").click();
    await expect(page.getByTestId("academic-course-audience-mode")).toContainText("Programs that see this course");
    owned = await (await instructorAPI.get(`/api/v1/courses/${courseID}`)).json() as any;
    expect(owned.live_revision.audience.mode).toBe("CUSTOMIZED");
    expect(owned.live_revision.audience.programs).toHaveLength(1);
    expect(owned.editable_revision.audience.mode).toBe("AUTOMATIC");
    expect(owned.editable_revision.audience.programs.length).toBeGreaterThan(1);

    await adminAPI.dispose();
    await instructorAPI.dispose();
    await instructorContext.close();
  });

  test("D1 Existing: adding a Subject the catalogue already has selects that one, never a duplicate", async ({ browser }) => {
    const instructorContext = await browser.newContext({ locale: "en-US" });
    const instructorSession = await signIn(instructorContext, INSTRUCTOR);
    const instructorAPI = await apiFor(instructorSession);
    const page = await instructorContext.newPage();
    await openStudio(page);
    const title = `T4D Existing ${Date.now()}`;
    const { courseID, notice } = await createCourseWithAddedSubject(page, title, { code: ALT_SUBJECT_CODE, titleEn: "Duplicate attempt" });
    expect(notice).toContain("This already exists, so the existing entry was selected.");

    const course = await (await instructorAPI.get(`/api/v1/courses/${courseID}`)).json() as any;
    expect(course.academic_context.subject.official_code).toBe(ALT_SUBJECT_CODE);
    const adminAPI = await apiFor(issueRotatingSession(ADMIN));
    const subjects = await (await adminAPI.get(`/api/v1/admin/academic/institutions/${course.institution_id}/subjects?q=${encodeURIComponent(ALT_SUBJECT_CODE)}`)).json() as Array<any>;
    expect(subjects.filter((subject) => subject.official_code === ALT_SUBJECT_CODE)).toHaveLength(1);
    expect(subjects.find((subject) => subject.official_code === ALT_SUBJECT_CODE).id).toBe(course.subject_id);

    await adminAPI.dispose();
    await instructorAPI.dispose();
    await instructorContext.close();
  });

  test("D2 New: an added Subject is used at once, is reviewed afterwards, and stays the Admin's to edit", async ({ browser }) => {
    const instructorContext = await browser.newContext({ locale: "en-US" });
    const instructorSession = await signIn(instructorContext, INSTRUCTOR);
    const instructorAPI = await apiFor(instructorSession);
    const page = await instructorContext.newPage();
    await openStudio(page);
    const title = `T4D New ${Date.now()}`;
    const code = `T4D-${Date.now()}`;
    const { courseID, notice } = await createCourseWithAddedSubject(page, title, { code, titleEn: `Added ${title}` });
    expect(notice).toBeNull();
    await expect(page.getByTestId("academic-course-subject")).toContainText(code);

    const course = await (await instructorAPI.get(`/api/v1/courses/${courseID}`)).json() as any;
    expect(course.subject_id).toMatch(UUID_PATTERN);
    expect(course.academic_context.subject.official_code).toBe(code);
    const adminAPI = await apiFor(issueRotatingSession(ADMIN));
    const subjects = await (await adminAPI.get(`/api/v1/admin/academic/institutions/${course.institution_id}/subjects?q=${encodeURIComponent(code)}`)).json() as Array<any>;
    expect(subjects.filter((subject) => subject.official_code === code)).toHaveLength(1);
    // Adding is not owning: the Subject's metadata remains the Admin's.
    const mutate = await instructorAPI.patch(`/api/v1/admin/academic/subjects/${course.subject_id}`, {
      data: { title_en: "Tampered" },
    });
    expect(mutate.status()).toBe(403);

    // The new Subject waits in the Activity Center as needing attention.
    const adminContext = await browser.newContext({ locale: "en-US", viewport: { width: 1440, height: 900 } });
    await signIn(adminContext, ADMIN);
    const adminPage = await adminContext.newPage();
    await adminPage.goto("/en/admin/audit");
    // The review chips narrow the list at once (V3 prototype screen 36).
    const needsAttention = adminPage.getByTestId("admin-audit-review-NEEDS_ATTENTION");
    await needsAttention.click();
    await expect(needsAttention).toHaveAttribute("aria-pressed", "true");
    const row = adminPage.locator("table tbody tr").filter({ hasText: `Added ${title}` }).first();
    await expect(row).toBeVisible({ timeout: 15_000 });
    await expect(row).toContainText("Needs attention");
    // Named, with its code and university, so one added subject can be told from another.
    const target = row.getByTestId("admin-audit-target");
    await expect(target).toContainText(`Added ${title}`);
    await expect(target).toContainText(code);
    await expect(target).toContainText(LAUNCH_UNIVERSITY);
    await expect(row).toContainText("Recorded automatically");
    await expect(row).not.toContainText("Operator-provided");
    await expect(row).not.toContainText(course.subject_id);
    await adminContext.close();

    await adminAPI.dispose();
    await instructorAPI.dispose();
    await instructorContext.close();
  });

  test("D3 Retired: the Subject request queue and submission for review are refused by name", async () => {
    // D-119 retired both; an older client must get a named refusal, never a silent success.
    const instructorAPI = await apiFor(issueRotatingSession(INSTRUCTOR));
    const institutions = await (await instructorAPI.get("/api/v1/authoring/academic/institutions")).json() as Array<{ id: string; name_en: string }>;
    expect(institutions.some((item) => item.name_en === LAUNCH_UNIVERSITY)).toBe(true);
    const created = await instructorAPI.post("/api/v1/courses", {
      data: {
        title_ar: "مقرر", title_en: `T4D Retired ${Date.now()}`, description_ar: "وصف", description_en: "Desc",
        institution_id: institutions.find((item) => item.name_en === LAUNCH_UNIVERSITY)!.id,
      },
    });
    expect(created.status(), await created.text()).toBe(201);
    const course = await created.json() as any;
    const submit = await instructorAPI.post(`/api/v1/courses/${course.id}/revisions/${course.editable_revision.id}/submit`);
    expect(submit.status()).toBe(409);
    expect(await submit.text()).toContain("SUBMISSION_RETIRED");
    await instructorAPI.dispose();
  });
});
