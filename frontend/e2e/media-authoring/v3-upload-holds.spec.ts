import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { installIssuedSession, issueRotatingSession } from "../rotating-students";
import { openAuthoringSection, openCurriculumLesson, openCurriculumSection } from "../authoring-sections";

/**
 * D-119 items 12 and 13 — one active step must not cost an upload in flight.
 *
 * Against real MinIO: a lesson video upload keeps running while the Instructor moves to another
 * builder step (the step stays mounted, hidden), and leaving the workspace while it runs — a link,
 * the language switch — asks first; declining keeps the page and the upload. Once it has finished,
 * nothing is asked.
 */

const instructor = { email: "instructor@example.test", accountID: "a0000000-0000-0000-0000-000000000003" };
const institutionID = "91000000-0000-0000-0000-000000000001";
const subjectCode = "0418-101";

function multipartVideo(directory: string, name: string, freeMiB: number): string {
  const file = path.join(directory, name);
  execFileSync(
    "ffmpeg",
    ["-y", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=15", "-t", "2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-movflags", "+faststart", file],
    { stdio: "ignore" },
  );
  const free = Buffer.alloc(freeMiB * 1024 * 1024);
  free.writeUInt32BE(free.length, 0);
  free.write("free", 4, "ascii");
  fs.appendFileSync(file, free);
  return file;
}

test("an upload survives a step switch, and leaving the workspace while it runs asks first", async ({ browser }) => {
  test.setTimeout(6 * 60 * 1000);
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "gradex-holds-e2e-"));
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await installIssuedSession(context, issueRotatingSession(instructor));
  // The Next.js development indicator floats over the sidebar's bottom rows; it is dev-only.
  await context.addInitScript(() => {
    document.addEventListener("DOMContentLoaded", () => {
      const style = document.createElement("style");
      style.textContent = "nextjs-portal { display: none !important; }";
      document.head.appendChild(style);
    });
  });
  try {
    const page = await context.newPage();
    const asked: string[] = [];
    let answer = false;
    page.on("dialog", (dialog) => {
      asked.push(dialog.message());
      void (answer ? dialog.accept() : dialog.dismiss());
    });

    await page.goto("/en/instructor/courses");
    await page.getByTestId("toggle-new-course").click();
    await page.getByTestId("new-course-institution").selectOption(institutionID);
    await page.getByTestId("new-course-subject-search").fill(subjectCode);
    await page.getByTestId("new-course-subject-result").click();
    await page.getByTestId("new-course-title-ar").fill("حفظ الرفع");
    await page.getByTestId("new-course-title-en").fill(`Upload Hold ${Date.now()}`);
    await page.getByTestId("new-course-description-ar").fill("وصف");
    await page.getByTestId("new-course-description-en").fill("Desc");
    await page.getByTestId("create-course").click();
    await expect(page.getByTestId("authoring-notice")).toContainText("Course created");
    await openAuthoringSection(page, "CURRICULUM");
    await page.getByTestId("section-title-ar").fill("القسم");
    await page.getByTestId("section-title-en").fill("Hold Section");
    await page.getByTestId("add-section").click();
    const sectionRow = page.locator("[data-section-id]").filter({ hasText: "Hold Section" }).first();
    const sectionID = (await sectionRow.getAttribute("data-section-id"))!;
    await page.getByTestId(`lesson-title-ar-${sectionID}`).fill("الدرس");
    await page.getByTestId(`lesson-title-en-${sectionID}`).fill("Hold Lesson");
    await page.getByTestId(`add-lesson-${sectionID}`).click();
    // The open section's lessons are listed in its panel, not in its row (D-119 item 13).
    await expect(page.getByTestId(`section-panel-${sectionID}`)).toContainText("Hold Lesson");
    const control = page.locator('[data-testid^="lesson-video-upload-"]').first();
    const controlID = (await control.getAttribute("data-testid"))!;

    // Slow enough that the upload is still sending through every step below.
    const cdp = await context.newCDPSession(page);
    await cdp.send("Network.enable");
    await cdp.send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: 1024 * 1024 });
    await control.locator('input[type="file"]').setInputFiles(multipartVideo(directory, "hold.mp4", 30));
    await expect(control.locator('[data-upload-phase="UPLOADING"]')).toBeVisible({ timeout: 30_000 });
    const urlWhileUploading = page.url();

    // Another step: the Curriculum step stays mounted, hidden, with the upload still in it.
    await page.getByTestId("authoring-toggle-PRICING").click();
    await expect(page.getByTestId("authoring-workflow")).toHaveAttribute("data-active-step", "PRICING");
    const held = page.getByTestId("authoring-held-step-CURRICULUM");
    await expect(held).toBeHidden();
    await expect(held.getByTestId(controlID)).toHaveCount(1);
    const before = Number(await held.getByTestId(controlID).locator('[role="progressbar"]').first().getAttribute("aria-valuenow"));

    // Leaving the workspace asks; declining keeps the page and the upload.
    await page.getByTestId("workspace-sidebar").locator('a[href="/"]').click();
    await expect.poll(() => asked.length).toBe(1);
    expect(asked[0]).toContain("Videos are still uploading");
    expect(new URL(page.url()).pathname).toBe(new URL(urlWhileUploading).pathname);
    await page.getByTestId("sidebar-language").click();
    await expect.poll(() => asked.length).toBe(2);
    expect(new URL(page.url()).pathname.startsWith("/en/")).toBe(true);

    // Back on Curriculum the very same control is there, further along, and it finishes.
    await page.getByTestId("authoring-toggle-CURRICULUM").click();
    await expect(page.getByTestId("authoring-held-step-CURRICULUM")).toHaveCount(0);
    const progress = Number(await control.locator('[role="progressbar"]').first().getAttribute("aria-valuenow"));
    expect(progress).toBeGreaterThanOrEqual(before);
    await cdp.send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
    await expect(control.getByText("Video attached to this lesson.", { exact: true })).toBeVisible({ timeout: 4 * 60 * 1000 });

    // Nothing is running now: leaving is not asked about.
    answer = true;
    await page.getByTestId("workspace-sidebar").locator('a[href="/"]').click();
    await page.waitForURL((url) => url.pathname === "/" || url.pathname === "/en" || url.pathname === "/ar");
    expect(asked).toHaveLength(2);
  } finally {
    await context.close();
    fs.rmSync(directory, { recursive: true, force: true });
  }
});

/**
 * D-119 item 13 — the curriculum explorer shows one lesson's inspector at a time. A lesson whose video
 * is still uploading keeps its inspector mounted, hidden, while the Instructor opens another lesson
 * and another section, so the upload is never torn down by navigating the explorer.
 */
test("an upload survives opening another lesson and another section", async ({ browser }) => {
  test.setTimeout(6 * 60 * 1000);
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "gradex-holds-explorer-e2e-"));
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await installIssuedSession(context, issueRotatingSession(instructor));
  try {
    const page = await context.newPage();
    await page.goto("/en/instructor/courses");
    await page.getByTestId("toggle-new-course").click();
    await page.getByTestId("new-course-institution").selectOption(institutionID);
    await page.getByTestId("new-course-subject-search").fill(subjectCode);
    await page.getByTestId("new-course-subject-result").click();
    await page.getByTestId("new-course-title-ar").fill("حفظ الرفع في المستكشف");
    await page.getByTestId("new-course-title-en").fill(`Explorer Hold ${Date.now()}`);
    await page.getByTestId("new-course-description-ar").fill("وصف");
    await page.getByTestId("new-course-description-en").fill("Desc");
    await page.getByTestId("create-course").click();
    await expect(page.getByTestId("authoring-notice")).toContainText("Course created");
    await openAuthoringSection(page, "CURRICULUM");

    await page.getByTestId("section-title-ar").fill("القسم الأول");
    await page.getByTestId("section-title-en").fill("First Section");
    await page.getByTestId("add-section").click();
    const firstToggle = page.locator('[data-testid^="section-toggle-"]', { hasText: "First Section" });
    await expect(firstToggle).toBeVisible();
    const firstSectionID = (await firstToggle.getAttribute("data-testid"))!.replace("section-toggle-", "");
    for (const [ar, en] of [["الدرس أ", "Lesson A"], ["الدرس ب", "Lesson B"]]) {
      await page.getByTestId(`lesson-title-ar-${firstSectionID}`).fill(ar);
      await page.getByTestId(`lesson-title-en-${firstSectionID}`).fill(en);
      await page.getByTestId(`add-lesson-${firstSectionID}`).click();
      await expect(page.locator('[data-testid^="lesson-open-"]', { hasText: en })).toBeVisible();
    }
    const lessonIDOf = async (title: string) =>
      (await page.locator('[data-testid^="lesson-open-"]', { hasText: title }).getAttribute("data-testid"))!.replace("lesson-open-", "");
    const lessonA = await lessonIDOf("Lesson A");
    const lessonB = await lessonIDOf("Lesson B");

    await openCurriculumLesson(page, lessonA);
    const editorA = page.getByTestId(`lesson-editor-${lessonA}`);
    const control = editorA.locator('[data-testid^="lesson-video-upload-"]');
    await expect(control).toHaveCount(1);
    const controlID = (await control.getAttribute("data-testid"))!;

    // Slow enough that the upload is still sending through every switch below.
    const cdp = await context.newCDPSession(page);
    await cdp.send("Network.enable");
    await cdp.send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: 1024 * 1024 });
    await control.locator('input[type="file"]').setInputFiles(multipartVideo(directory, "explorer-hold.mp4", 30));
    await expect(control.locator('[data-upload-phase="UPLOADING"]')).toBeVisible({ timeout: 30_000 });
    const progressOf = async () =>
      Number(await page.getByTestId(controlID).locator('[role="progressbar"]').first().getAttribute("aria-valuenow"));
    const before = await progressOf();

    // Another lesson: B's inspector is the one shown; A's stays mounted, hidden, with its upload.
    await page.getByTestId(`lesson-open-${lessonB}`).click();
    await expect(page.getByTestId(`lesson-editor-${lessonB}`)).toBeVisible();
    await expect(editorA).toHaveCount(1);
    await expect(editorA).toBeHidden();
    await expect(page.getByTestId(controlID)).toHaveCount(1);

    // Another section, created while the upload runs: A's inspector is still held.
    await page.getByTestId("section-title-ar").fill("القسم الثاني");
    await page.getByTestId("section-title-en").fill("Second Section");
    await page.getByTestId("add-section").click();
    const secondToggle = page.locator('[data-testid^="section-toggle-"]', { hasText: "Second Section" });
    await expect(secondToggle).toBeVisible();
    const secondSectionID = (await secondToggle.getAttribute("data-testid"))!.replace("section-toggle-", "");
    await openCurriculumSection(page, secondSectionID);
    await expect(page.getByTestId(`section-panel-${firstSectionID}`)).toHaveCount(0);
    await expect(editorA).toHaveCount(1);
    await expect(editorA).toBeHidden();
    await expect(page.getByTestId(controlID)).toHaveCount(1);

    // Back to A: the very same control, further along, and it finishes.
    await openCurriculumLesson(page, lessonA);
    await expect(editorA).toBeVisible();
    expect(await progressOf()).toBeGreaterThanOrEqual(before);
    await cdp.send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
    await expect(page.getByTestId(controlID).getByText("Video attached to this lesson.", { exact: true })).toBeVisible({ timeout: 4 * 60 * 1000 });
    await expect(page.getByTestId(`lesson-video-ref-${lessonA}`)).toHaveAttribute("data-video-attached", "true");
  } finally {
    await context.close();
    fs.rmSync(directory, { recursive: true, force: true });
  }
});
