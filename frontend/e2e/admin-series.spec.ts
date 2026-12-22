import { expect, test } from "@playwright/test";
import { addLesson, createSeries, lessonPanel, lessonRow, saveLesson, uploadInto } from "./admin-content";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/** US1 — an admin builds a series with audio lessons (T015; quickstart §1). Real files, real storage. */

test("an admin creates a علم, a series and three lessons with audio, and publishes them", async ({ context }) => {
  test.setTimeout(180_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 1440, height: 900 });

  await test.step("a علم, from the علوم tab", async () => {
    await page.goto("/admin/series?tab=taxonomy");
    const list = page.getByTestId("terms-categories");
    await list.getByLabel("اسم العلم").fill("علم الاختبار");
    await list.getByRole("button", { name: "إضافة علم" }).click();
    await expect(list.getByRole("listitem").last()).toContainText("علم الاختبار");
    await expect(list.getByRole("listitem").last()).toContainText("مش مستخدم");
  });

  await createSeries(page, "سلسلة الاختبار الأولى", "علم الاختبار");
  // US1, scenario 2: a new series is a draft, and its editor opens on the series' own fields.
  await expect(page.getByTestId("series-form")).toBeVisible();
  await expect(page.getByText("مسودة", { exact: true }).first()).toBeVisible();

  for (const [index, title] of ["الدرس التجريبي الأول", "الدرس التجريبي الثاني", "الدرس التجريبي الثالث"].entries()) {
    await test.step(title, async () => {
      await addLesson(page, title);
      const panel = lessonPanel(page);
      await expect(panel.getByRole("heading", { name: `تعديل الدرس ${index + 1}` })).toBeVisible();

      if (index === 0) {
        // BR-C3: nothing to play, so it cannot be published, and it stays a draft.
        await panel.getByLabel("النشر").selectOption("published");
        await saveLesson(page);
        await expect(panel.getByRole("alert")).toHaveText("مينفعش تنشر من غير فيديو أو ملف صوت.");
        await expect(lessonRow(page, title)).toContainText("مسودة");
      }

      await uploadInto(panel.getByTestId("lesson-audio"), "silent-3s.mp3");
      await panel.getByLabel("النشر").selectOption("published");
      await saveLesson(page);
      await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");
      await expect(panel.getByTestId("lesson-audio")).toContainText("silent-3s.mp3 · 0:03");
      await expect(lessonRow(page, title)).toContainText("silent-3s.mp3 (مرفوع)");
      await expect(lessonRow(page, title)).toContainText("منشور");
    });
  }

  await test.step("the published file is served", async () => {
    const href = await lessonPanel(page).getByRole("link", { name: "افتح silent-3s.mp3" }).getAttribute("href");
    const file = await page.request.get(href!);
    expect(file.status()).toBe(200);
    expect(file.headers()["content-type"]).toBe("audio/mpeg");
  });

  await test.step("the series is published", async () => {
    await page.getByRole("button", { name: "بيانات السلسلة" }).click();
    const form = page.getByTestId("series-form");
    await form.getByLabel("النشر").selectOption("published");
    await form.getByRole("button", { name: "حفظ السلسلة" }).click();
    await expect(form.getByTestId("notice")).toHaveText("اتحفظت السلسلة.");
  });

  await page.goto("/admin/series");
  const row = page.getByTestId("series-table").getByRole("row").filter({ hasText: "سلسلة الاختبار الأولى" });
  await expect(row).toContainText("منشور");
  await expect(row).toContainText("3 (3 منشور)");

  await test.step("a علم in use cannot be deleted", async () => {
    await page.goto("/admin/series?tab=taxonomy");
    await page.getByRole("button", { name: "حذف علم الاختبار" }).click();
    const dialog = page.getByRole("alertdialog").or(page.getByRole("dialog"));
    await dialog.getByRole("button", { name: "حذف" }).click();
    await expect(dialog).toContainText("مينفعش يتشال: مستخدم في 1.");
  });
});

test("a file that is not MP3 audio is refused with the reason, and the lesson keeps what it had", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة الملف المرفوض");
  await addLesson(page, "درس بملف مرفوض");
  const field = lessonPanel(page).getByTestId("lesson-audio");
  await field.locator('input[type="file"]').setInputFiles(`${__dirname}/fixtures/not-audio.mp3`);
  await expect(field.getByRole("alert")).toHaveText("الملف مش سليم أو نوعه الحقيقي مختلف عن اسمه.", { timeout: 30_000 });
  await field.locator('input[type="file"]').setInputFiles(`${__dirname}/fixtures/one-page.pdf`);
  await expect(field.getByRole("alert")).toHaveText("نوع الملف ده مش مقبول هنا.");
  await page.reload();
  await expect(lessonPanel(page).getByTestId("lesson-audio")).toContainText("اختار ملف");
});

test("a lesson number already used is refused on its field, and the two can be swapped", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة ترتيب الدروس");
  await addLesson(page, "درس أول الترتيب");
  await addLesson(page, "درس تاني الترتيب");
  const panel = lessonPanel(page);
  await panel.getByLabel("الرقم").fill("١");
  await saveLesson(page);
  await expect(panel).toContainText("الرقم ده مستخدم في درس تاني.");
  await panel.getByRole("button", { name: "تبديل مع الدرس 1" }).click();
  await expect(panel.getByTestId("notice")).toHaveText("الرقمين اتبدلوا.");
  await expect(page.getByTestId("lessons-table").locator("tbody").getByRole("row").first()).toContainText("درس تاني الترتيب");
});

test("a save over someone else's change is refused, and nothing is overwritten", async ({ context }) => {
  const mine = await signInWithSeededSession(context, ADMIN);
  await createSeries(mine, "سلسلة التعارض");
  await addLesson(mine, "درس التعارض");
  const theirs = await context.newPage();
  await theirs.goto(mine.url());
  await lessonPanel(theirs).getByLabel("العنوان", { exact: true }).fill("عنوان من الأدمن التاني");
  await saveLesson(theirs);
  await expect(lessonPanel(theirs).getByTestId("notice")).toHaveText("اتحفظ الدرس.");

  await lessonPanel(mine).getByLabel("العنوان", { exact: true }).fill("عنوان متأخر");
  await saveLesson(mine);
  await expect(lessonPanel(mine).getByRole("alert")).toContainText("اتعدّل من حد تاني؛ حدّث الصفحة");
  mine.on("dialog", (dialog) => void dialog.accept());
  await lessonPanel(mine).getByRole("button", { name: "حدّث الصفحة" }).click();
  await expect(lessonPanel(mine).getByLabel("العنوان", { exact: true })).toHaveValue("عنوان من الأدمن التاني");
});

test("unsaved changes are asked about before another lesson opens", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة التعديلات");
  await addLesson(page, "درس محفوظ");
  await page.getByRole("button", { name: "إضافة درس" }).click();
  await lessonPanel(page).getByLabel("العنوان", { exact: true }).fill("درس مش محفوظ");
  await page.getByRole("button", { name: "درس محفوظ" }).click();
  await expect(page.getByText("في تعديلات ماتحفظتش")).toBeVisible();
  await page.getByRole("button", { name: "إلغاء", exact: true }).click();
  await expect(lessonPanel(page).getByLabel("العنوان", { exact: true })).toHaveValue("درس مش محفوظ");
  await page.getByRole("button", { name: "درس محفوظ" }).click();
  await page.getByRole("button", { name: "كمّل من غير حفظ" }).click();
  await expect(lessonPanel(page).getByLabel("العنوان", { exact: true })).toHaveValue("درس محفوظ");
});
