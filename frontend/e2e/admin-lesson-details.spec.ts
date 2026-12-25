import { expect, test } from "./test";
import { addLesson, createSeries, fixture, lessonPanel, lessonRow, saveLesson, uploadInto } from "./admin-content";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { youTube } from "./youtube";

/** US2 — video links, documents, hide, delete and restore (T027). */

const ID = "dQw4w9WgXcQ";
const LINKS = [
  `https://www.youtube.com/watch?v=${ID}&t=30s`,
  `https://youtu.be/${ID}?si=abc`,
  `https://www.youtube.com/shorts/${ID}`,
  `https://youtube.com/live/${ID}`,
  `https://m.youtube.com/embed/${ID}`,
];

test("every common YouTube link form is stored as the same video, and anything else is refused", async ({ context }) => {
  test.setTimeout(90_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة الروابط");
  await addLesson(page, "درس الروابط");
  const panel = lessonPanel(page);
  const row = lessonRow(page, "درس الروابط");
  // The columns are number, title (a row heading), video, audio and state.
  const video = row.getByRole("cell").nth(1);

  // Since spec 005 our own film is the third source; its suite is admin-own-video.spec.ts.
  await expect(panel.getByRole("radio", { name: "فيديو مرفوع" })).toBeEnabled();

  for (const link of LINKS) {
    await test.step(link, async () => {
      await panel.getByRole("radio", { name: "يوتيوب" }).check();
      await panel.getByLabel("رابط الفيديو").fill(link);
      await saveLesson(page);
      await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");
      await expect(panel.getByLabel("رابط الفيديو")).toHaveValue(new RegExp(ID));
      await expect(video).toHaveText("يوتيوب");
      // Scenario 2: بدون فيديو clears the link.
      await panel.getByRole("radio", { name: "بدون فيديو" }).check();
      await saveLesson(page);
      await expect(video).toHaveText("مفيش لسه");
    });
  }

  await panel.getByRole("radio", { name: "يوتيوب" }).check();
  await panel.getByLabel("رابط الفيديو").fill("https://example.com/watch?v=dQw4w9WgXcQ");
  await saveLesson(page);
  await expect(panel).toContainText("ده مش رابط فيديو يوتيوب.");
  await expect(video).toHaveText("مفيش لسه");
});

test("an admin who pastes a link reads whether the site can play it, and can save either way", async ({ context }) => {
  test.setTimeout(90_000);
  await youTube({ do: "reset" });
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة فحص الروابط");
  await addLesson(page, "درس فحص الروابط");
  const panel = lessonPanel(page);
  const link = panel.getByLabel("رابط الفيديو");
  const line = panel.getByTestId("link-check");
  let asked = 0;
  page.on("request", (request) => {
    if (request.url().endsWith("/youtube/video-checks")) asked += 1;
  });
  await panel.getByRole("radio", { name: "يوتيوب" }).check();
  await expect(line).toHaveText("بيشتغل بمشغّل يوتيوب");

  // One question for a link that is typed letter by letter.
  await link.pressSequentially("https://youtu.be/testvid0001", { delay: 20 });
  await expect(line).toHaveText("التضمين متاح · بيشتغل بمشغّل يوتيوب");
  expect(asked).toBe(1);
  for (const [video, words] of [
    ["testvid0019", "صاحب الفيديو قفل تشغيله برّه يوتيوب. الزائر هيلاقي رابط بس."],
    ["testvid0007", "الفيديو ده خاص أو مش موجود على يوتيوب."],
  ]) {
    await link.fill(`https://youtu.be/${video}`);
    await expect(line).toHaveText(words);
  }
  await saveLesson(page);
  await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");

  await test.step("without an answer the line stays as it was, and saving works", async () => {
    await youTube({ do: "fail", as: "500" });
    const answer = page.waitForResponse("**/youtube/video-checks");
    await link.fill("https://youtu.be/testvid0002");
    expect((await answer).status()).toBe(503);
    await expect(line).toHaveText("بيشتغل بمشغّل يوتيوب");
    await saveLesson(page);
    await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");
    await youTube({ do: "work" });
  });
});

test("a lesson's PDFs are added, renamed, ordered and removed; a series gets a cover and a matn", async ({ context }) => {
  test.setTimeout(120_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة الملفات");

  await test.step("cover and matn", async () => {
    const form = page.getByTestId("series-form");
    await uploadInto(form.getByTestId("series-cover"), "cover.png");
    await uploadInto(form.getByTestId("series-matn"), "one-page.pdf");
    await form.getByRole("button", { name: "حفظ السلسلة" }).click();
    await expect(form.getByTestId("notice")).toHaveText("اتحفظت السلسلة.");
    await expect(form.getByTestId("series-cover")).toContainText("cover.png");
    await expect(form.getByTestId("series-matn")).toContainText("one-page.pdf");
    await form.getByTestId("series-cover").getByRole("button", { name: "شيل" }).click();
    await form.getByRole("button", { name: "حفظ السلسلة" }).click();
    // The field empties at once. Until the save ends the form is unsaved, and leaving it asks first.
    await expect(form.getByTestId("notice")).toHaveText("اتحفظت السلسلة.");
    await expect(form.getByTestId("series-cover")).toContainText("اختار ملف");
  });

  await addLesson(page, "درس المرفقات");
  const attachments = lessonPanel(page).getByTestId("attachments");
  const input = attachments.locator('input[type="file"]');
  await input.setInputFiles(fixture("one-page.pdf"));
  await expect(attachments.getByRole("listitem")).toHaveCount(1, { timeout: 30_000 });
  await expect(attachments.getByLabel("عنوان المرفق 1")).toHaveValue("one-page");
  await attachments.getByLabel("عنوان المرفق 1").fill("المرفق الأول");
  await attachments.getByLabel("عنوان المرفق 1").press("Enter");
  await expect(attachments.getByRole("button", { name: "شيل «المرفق الأول»" })).toBeVisible();

  await input.setInputFiles(fixture("one-page.pdf"));
  await expect(attachments.getByRole("listitem")).toHaveCount(2, { timeout: 30_000 });
  await attachments.getByRole("button", { name: "قدّم «one-page»" }).click();
  await expect(attachments.getByLabel("عنوان المرفق 1")).toHaveValue("one-page");

  await input.setInputFiles(fixture("silent-3s.mp3"));
  await expect(attachments.getByRole("alert")).toHaveText("نوع الملف ده مش مقبول هنا.");

  await attachments.getByRole("button", { name: "شيل «one-page»" }).click();
  await page.getByRole("button", { name: "شيل", exact: true }).last().click();
  await expect(attachments.getByRole("listitem")).toHaveCount(1);
  await page.reload();
  await expect(attachments.getByLabel("عنوان المرفق 1")).toHaveValue("المرفق الأول");
});

test("a published lesson is hidden, and a deleted series comes back from المحذوفات with its lessons", async ({ context }) => {
  test.setTimeout(90_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة الحذف");
  await addLesson(page, "درس الإخفاء");
  const editor = page.url();
  const panel = lessonPanel(page);
  await panel.getByRole("radio", { name: "يوتيوب" }).check();
  await panel.getByLabel("رابط الفيديو").fill(LINKS[1]);
  await panel.getByLabel("النشر").selectOption("published");
  await saveLesson(page);
  await expect(lessonRow(page, "درس الإخفاء")).toContainText("منشور");
  await panel.getByLabel("النشر").selectOption("hidden");
  await saveLesson(page);
  await expect(lessonRow(page, "درس الإخفاء")).toContainText("مخفي");

  await page.getByRole("button", { name: "بيانات السلسلة" }).click();
  await page.getByRole("button", { name: "حذف السلسلة" }).click();
  await page.getByRole("button", { name: "حذف", exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/series$/);
  await expect(page.getByTestId("series-table")).not.toContainText("سلسلة الحذف");

  await page.goto("/admin/series?tab=trash");
  const row = page.getByTestId("trash-table").getByRole("row").filter({ hasText: "سلسلة الحذف" });
  await expect(row).toContainText("ومعاها 1 درس");
  await expect(row).toContainText("30 يوم");
  await row.getByRole("button", { name: "استرجاع سلسلة الحذف" }).click();
  await expect(page.getByTestId("notice")).toHaveText("«سلسلة الحذف» رجع زي ما كان.");
  await page.goto(editor);
  await expect(lessonRow(page, "درس الإخفاء")).toContainText("مخفي");
});
