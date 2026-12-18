import { test, expect, request as playwrightRequest, type APIRequestContext, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { issueRotatingSession } from "../rotating-students";
import { frontendOrigin } from "../../src/lib/api/e2e-ports";
import { openAuthoringSection, reopenCourseFromDirectory } from "../authoring-sections";

/*
  Smart Matching and the workspace upload queue (D-119 item 12), end to end: real MP4s, real
  multipart uploads to MinIO, the real worker processing them. Nothing is simulated.
*/

const instructor = { email: "instructor@example.test", accountID: "a0000000-0000-0000-0000-000000000003" };
// seedLandingAcademicFixtures owns this institution and subject in every isolated run.
const institutionID = "91000000-0000-0000-0000-000000000001";
const subjectCode = "0418-101";

function api(session: ReturnType<typeof issueRotatingSession>): Promise<APIRequestContext> {
  return playwrightRequest.newContext({
    baseURL: frontendOrigin(),
    extraHTTPHeaders: {
      Origin: frontendOrigin(),
      Cookie: `${session.cookie_name}=${session.cookie_value}`,
      "X-CSRF-Token": session.csrf_token,
      Accept: "application/json, application/problem+json",
    },
  });
}

function sampleVideo(directory: string, name: string): string {
  const file = path.join(directory, name);
  execFileSync(
    "ffmpeg",
    ["-y", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=15", "-t", "2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", file],
    { stdio: "ignore" },
  );
  return file;
}

type Curriculum = { courseID: string; revisionID: string; lessons: Record<string, string>; sections: Record<string, string> };

async function createCourse(page: Page, owner: APIRequestContext): Promise<Curriculum> {
  await page.goto("/en/instructor/courses");
  await page.getByTestId("toggle-new-course").click();
  await page.getByTestId("new-course-institution").selectOption(institutionID);
  await page.getByTestId("new-course-subject-search").fill(subjectCode);
  const subject = page.getByTestId("new-course-subject-result").filter({ hasText: subjectCode });
  await expect(subject).toHaveCount(1);
  await subject.click();
  await page.getByTestId("new-course-title-ar").fill("مقرر المطابقة الذكية");
  await page.getByTestId("new-course-title-en").fill(`Smart Matching ${Date.now()}`);
  await page.getByTestId("new-course-description-ar").fill("وصف");
  await page.getByTestId("new-course-description-en").fill("Desc");
  await page.getByTestId("create-course").click();
  await expect(page.getByTestId("authoring-notice")).toContainText("Course created");
  const context = page.getByTestId("selected-course-context");
  const courseID = (await context.getAttribute("data-course-id"))!;
  const revisionID = (await context.getAttribute("data-revision-id"))!;
  const base = `/api/v1/courses/${courseID}/revisions/${revisionID}`;
  const sections: Record<string, string> = {};
  const lessons: Record<string, string> = {};
  for (const [section, titles] of [
    ["Limits", ["Limit definition", "Limit laws"]],
    ["Derivatives", ["Chain rule"]],
  ] as const) {
    const created = await owner.post(`${base}/sections`, { data: { title_ar: `قسم ${section}`, title_en: section } });
    expect(created.status(), await created.text()).toBe(201);
    sections[section] = ((await created.json()) as { id: string }).id;
    for (const title of titles) {
      const lesson = await owner.post(`${base}/sections/${sections[section]}/lessons`, { data: { title_ar: `درس ${title}`, title_en: title } });
      expect(lesson.status(), await lesson.text()).toBe(201);
      lessons[title] = ((await lesson.json()) as { id: string }).id;
    }
  }
  await reopenCourseFromDirectory(page, courseID);
  await openAuthoringSection(page, "CURRICULUM");
  return { courseID, revisionID, lessons, sections };
}

test("files are proposed, confirmed by the Instructor, then uploaded and processed from the queue", async ({ browser }, testInfo) => {
  test.setTimeout(6 * 60 * 1000);
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "gradex-matching-e2e-"));
  const session = issueRotatingSession(instructor);
  const owner = await api(session);
  const context = await browser.newContext();
  const origin = new URL(frontendOrigin());
  await context.addCookies([
    { name: session.cookie_name, value: session.cookie_value, domain: origin.hostname, path: "/", httpOnly: true, secure: true, sameSite: "Strict" },
  ]);
  try {
    const page = await context.newPage();
    const course = await createCourse(page, owner);

    // Nothing may be created or uploaded before Confirm.
    const writes: string[] = [];
    page.on("request", (request) => {
      const url = new URL(request.url());
      if (request.method() === "POST" && (url.pathname.includes("/media/uploads") || url.pathname.endsWith("/lessons"))) writes.push(url.pathname);
      if (request.method() === "PUT" && url.searchParams.has("partNumber")) writes.push("PUT part");
    });

    const files = [
      sampleVideo(directory, "01-01 intro (phone).mp4"),
      sampleVideo(directory, "chain rule final.mp4"),
      sampleVideo(directory, "Taylor series.mp4"),
    ];
    const notes = path.join(directory, "notes.pdf");
    fs.writeFileSync(notes, "%PDF-1.4 not a video");
    await page.getByTestId("smart-matching-files").setInputFiles([...files, notes]);

    const row = (index: number) => page.getByTestId(`smart-matching-row-${index}`);
    await expect(row(0)).toHaveAttribute("data-lesson-id", course.lessons["Limit definition"]);
    await expect(page.getByTestId("smart-matching-reason-0")).toContainText("Section 1, lesson 1 in the file name");
    await expect(row(1)).toHaveAttribute("data-lesson-id", course.lessons["Chain rule"]);
    await expect(page.getByTestId("smart-matching-reason-1")).toContainText("matches the lesson title");
    // No lesson matches: proposed as a new lesson in the last section, titled from the file name.
    await expect(row(2)).toHaveAttribute("data-destination", "NEW");
    await expect(page.getByTestId("smart-matching-new-title-en-2")).toHaveValue("Taylor series");
    await expect(page.getByTestId("smart-matching-new-section-2")).toHaveValue(course.sections["Derivatives"]);
    await expect(page.getByTestId("smart-matching-issues-2")).toContainText("both titles");
    await expect(page.getByTestId("smart-matching-issues-3")).toContainText("Only MP4 videos");
    await expect(page.getByTestId("smart-matching-confirm")).toBeDisabled();
    await expect(page.getByTestId("smart-matching-unresolved")).toContainText("2 files still need a destination");

    // Two files to one lesson is refused until one of them moves.
    await page.getByTestId("smart-matching-destination-1").selectOption(course.lessons["Limit definition"]);
    await expect(page.getByTestId("smart-matching-issues-0")).toContainText("same lesson");
    await expect(page.getByTestId("smart-matching-reason-1")).toContainText("Your choice");
    await page.getByTestId("smart-matching-destination-1").selectOption(course.lessons["Chain rule"]);
    await expect(page.getByTestId("smart-matching-issues-0")).toHaveCount(0);

    await page.getByTestId("smart-matching-new-title-ar-2").fill("متسلسلات تايلور");
    await page.getByTestId("smart-matching-destination-3").selectOption("SKIP");
    await expect(page.getByTestId("smart-matching-summary")).toContainText("3 to upload: 2 into empty lessons, 0 replacements, 1 new lessons. 1 not uploaded.");
    await expect(page.getByTestId("smart-matching-confirm")).toBeEnabled();

    for (const locale of ["en"] as const) {
      const results = await new AxeBuilder({ page }).include('[data-testid="smart-matching"]').withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
      expect(results.violations, `${locale} axe`).toEqual([]);
    }
    await page.getByTestId("smart-matching").screenshot({ path: testInfo.outputPath("smart-matching-review.png") });
    expect(writes, "nothing is created or uploaded before Confirm").toEqual([]);

    await page.getByTestId("smart-matching-confirm").click();
    await expect(page.getByTestId("smart-matching-notice")).toContainText("3 uploads started");
    await expect(page.getByTestId("smart-matching-rows")).toHaveCount(0);

    // The new lesson exists, in the chosen section, with both titles.
    const detail = async () =>
      (await (await owner.get(`/api/v1/courses/${course.courseID}`)).json()) as {
        editable_revision: { sections: Array<{ id: string; lessons?: Array<{ id: string; title_en: string; title_ar: string; video_asset_version_id?: string; video_asset_state?: string }> }> };
      };
    const derivatives = (await detail()).editable_revision.sections.find((section) => section.id === course.sections["Derivatives"])!;
    const taylor = derivatives.lessons!.find((lesson) => lesson.title_en === "Taylor series")!;
    expect(taylor.title_ar).toBe("متسلسلات تايلور");

    // The queue is visible across the workspace and carries every job to Ready.
    const toggle = page.getByTestId("upload-queue-toggle");
    await expect(toggle).toBeVisible();
    await toggle.click();
    await expect(page.getByTestId("upload-queue-panel")).toBeVisible();
    for (const lessonID of [course.lessons["Limit definition"], course.lessons["Chain rule"], taylor.id]) {
      await expect(page.getByTestId(`upload-job-${lessonID}`)).toHaveAttribute("data-state", "READY", { timeout: 4 * 60 * 1000 });
    }
    await page.getByTestId("upload-queue-panel").screenshot({ path: testInfo.outputPath("upload-queue-ready.png") });

    const after = (await detail()).editable_revision.sections.flatMap((section) => section.lessons ?? []);
    for (const lessonID of [course.lessons["Limit definition"], course.lessons["Chain rule"], taylor.id]) {
      const lesson = after.find((candidate) => candidate.id === lessonID)!;
      expect(lesson.video_asset_version_id, lessonID).toBeTruthy();
      expect(lesson.video_asset_state).toBe("READY");
    }
    // The lesson nobody chose stays empty.
    expect(after.find((lesson) => lesson.id === course.lessons["Limit laws"])!.video_asset_version_id ?? null).toBeNull();

    await page.getByTestId("upload-queue-clear").click();
    await expect(page.getByTestId("upload-queue")).toHaveCount(0);
  } finally {
    await context.close();
    await owner.dispose();
    fs.rmSync(directory, { recursive: true, force: true });
  }
});

test("opening another lesson does not stop an upload that is still sending bytes", async ({ browser }) => {
  test.setTimeout(4 * 60 * 1000);
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "gradex-switch-e2e-"));
  const session = issueRotatingSession(instructor);
  const owner = await api(session);
  const context = await browser.newContext();
  const origin = new URL(frontendOrigin());
  await context.addCookies([
    { name: session.cookie_name, value: session.cookie_value, domain: origin.hostname, path: "/", httpOnly: true, secure: true, sameSite: "Strict" },
  ]);
  try {
    const page = await context.newPage();
    const course = await createCourse(page, owner);
    const first = course.lessons["Limit definition"];
    const second = course.lessons["Limit laws"];
    // A slow link keeps the transfer running while the Instructor moves to another lesson.
    const cdp = await context.newCDPSession(page);
    await cdp.send("Network.enable");
    await cdp.send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: 64 * 1024 });
    const video = sampleVideo(directory, "switch.mp4");
    // A valid ISO-BMFF free box makes the short video big enough to still be sending when the
    // Instructor switches lessons (about 30 s at the throttled rate).
    const free = Buffer.alloc(2 * 1024 * 1024);
    free.writeUInt32BE(free.length, 0);
    free.write("free", 4, "ascii");
    fs.appendFileSync(video, free);
    const aborted: string[] = [];
    page.on("requestfailed", (request) => {
      if (request.method() === "PUT") aborted.push(request.failure()?.errorText ?? "failed");
    });

    await page.getByTestId(`lesson-open-${first}`).click();
    await page.getByTestId(`lesson-video-file-${first}`).setInputFiles(video);
    await expect(page.getByTestId(`lesson-video-phase-${first}`)).toHaveAttribute("data-upload-phase", "UPLOADING", { timeout: 30_000 });

    // Another lesson becomes the one on screen; the first editor is hidden, not unmounted.
    await page.getByTestId(`lesson-open-${second}`).click();
    await expect(page.getByTestId(`lesson-editor-${second}`)).toBeVisible();
    await expect(page.getByTestId(`lesson-editor-${first}`)).toBeHidden();
    await expect(page.locator('[data-testid^="lesson-editor-"]').filter({ visible: true })).toHaveCount(1);

    await cdp.send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
    // The upload finishes and is attached without the Instructor coming back.
    await expect
      .poll(async () => {
        const detail = (await (await owner.get(`/api/v1/courses/${course.courseID}`)).json()) as {
          editable_revision: { sections: Array<{ lessons?: Array<{ id: string; video_asset_version_id?: string }> }> };
        };
        return detail.editable_revision.sections.flatMap((section) => section.lessons ?? []).find((lesson) => lesson.id === first)?.video_asset_version_id ?? null;
      }, { timeout: 2 * 60 * 1000 })
      .not.toBeNull();
    expect(aborted, "no part transfer was cut off by the lesson switch").toEqual([]);

    // Once nothing is moving, only the active lesson's editor stays mounted.
    await page.getByTestId(`lesson-open-${first}`).click();
    await expect(page.getByTestId(`lesson-video-ref-${first}`)).toHaveAttribute("data-video-attached", "true", { timeout: 2 * 60 * 1000 });
  } finally {
    await context.close();
    await owner.dispose();
    fs.rmSync(directory, { recursive: true, force: true });
  }
});
