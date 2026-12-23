import type { Page } from "@playwright/test";
import { todayInCairo } from "../../src/lib/formatters/relative-day";
import { ADMIN, STUDENT } from "../session/principals";
import { signInWithSeededSession } from "../session/sign-in";
import { expect, test } from "./test";

/** US7 — the weekly schedule, and the tab where an admin keeps it (FR-028–FR-030, SC-009; Schedule artboard). */

const NOTICE = "درس الأربعاء ملغي للاختبار.";
const FIRST = "درس الاختبار الأول";
const SECOND = "درس الاختبار الثاني";

/** The day in Cairo that is this many days from today. */
function dayFromToday(days: number): string {
  const day = new Date(`${todayInCairo()}T00:00:00Z`);
  day.setUTCDate(day.getUTCDate() + days);
  return day.toISOString().slice(0, 10);
}

const weekOf = (page: Page) => page.getByRole("main").getByRole("listitem");

test("the week runs from Saturday to Friday, with the mosque, the notice and links to the series", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/schedule");
  await expect(weekOf(page)).toHaveText([/^السبت/, /^الأحد/, /^الثلاثاء/, /^الخميس/, /^الجمعة/]);
  await expect(page.getByTestId("mosque-card")).toContainText("مسجد الدفراوي");
  await expect(page.getByRole("link", { name: "الخريطة" })).toHaveAttribute("href", /^https:/);
  await expect(page.getByRole("note")).toHaveText("درس الخميس ملغي هذا الأسبوع، ويرجع الخميس الجاي إن شاء الله.");
  await expect(weekOf(page).nth(3)).toContainText("ملغي هذا الأسبوع");
  // The sermon has no series, so it leads nowhere.
  await expect(weekOf(page).last().getByRole("link")).toHaveCount(0);

  // Only the times' own sentence stands under the week: nothing speaks about the admin panel (D14).
  const main = page.getByRole("main");
  await expect(main).toContainText("مواعيد الدروس مرتبطة بأوقات الصلاة في القاهرة.");
  await expect(main).not.toContainText(/الأدمن|لوحة التحكم|الإعدادات/);

  await weekOf(page).nth(1).getByRole("link").click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("شرح كتاب التوحيد");
});

test("an admin adds, orders and cancels lessons, and visitors see it at once on both pages", async ({ browser, context }) => {
  test.setTimeout(120_000);
  const visitor = await (await browser.newContext()).newPage();
  const admin = await signInWithSeededSession(context, ADMIN);
  await admin.setViewportSize({ width: 390, height: 844 });
  await admin.goto("/admin/settings?tab=schedule");
  const entries = admin.getByTestId("schedule-entries").getByRole("listitem");
  const form = admin.getByTestId("schedule-form");
  const notice = admin.getByTestId("notice");
  const save = form.getByRole("button", { name: "حفظ" });
  await expect(entries).toHaveCount(6);

  // The time and the title are asked for before anything is stored.
  await admin.getByRole("button", { name: "إضافة درس للجدول" }).click();
  await save.click();
  await expect(form.getByText("مطلوب.")).toBeVisible();
  for (const title of [FIRST, SECOND]) {
    if (title === SECOND) await admin.getByRole("button", { name: "إضافة درس للجدول" }).click();
    await form.getByLabel("اليوم", { exact: true }).selectOption("الأربعاء");
    await form.getByLabel("الوقت").fill("بعد العصر");
    await form.getByLabel("عنوان الدرس").fill(title);
    await save.click();
    await expect(notice).toHaveText("الدرس اتضاف للجدول.");
  }
  const wednesday = entries.filter({ hasText: "الأربعاء" });
  await expect(wednesday).toHaveText([new RegExp(FIRST), new RegExp(SECOND)]);
  await wednesday.last().getByRole("button", { name: `قدّم ${SECOND} (الأربعاء)` }).click();
  await expect(wednesday).toHaveText([new RegExp(SECOND), new RegExp(FIRST)]);

  // Leaving a changed form asks first.
  await wednesday.last().getByRole("button", { name: `تعديل ${FIRST} (الأربعاء)` }).click();
  await form.getByRole("switch", { name: "الدرس ملغي في الفترة دي" }).click();
  await form.getByRole("button", { name: "إلغاء" }).click();
  await admin.getByRole("dialog").getByRole("button", { name: "إلغاء" }).click();
  // A cancelled lesson says why, and until when.
  await save.click();
  await expect(form.getByText("مطلوب.")).toBeVisible();
  await form.getByLabel("نص التنبيه").fill(NOTICE);
  await form.getByLabel("آخر يوم للتنبيه").fill(dayFromToday(0));
  await save.click();
  await expect(notice).toHaveText("اتحفظ التعديل.");
  await expect(wednesday.last()).toContainText("ملغي لحد");

  await visitor.goto("/schedule");
  const lessons = weekOf(visitor).filter({ hasText: "الأربعاء" });
  await expect(lessons).toHaveText([new RegExp(SECOND), new RegExp(`${FIRST}.*ملغي هذا الأسبوع`)]);
  await expect(visitor.getByRole("note").filter({ hasText: NOTICE })).toBeVisible();
  await visitor.goto("/");
  await expect(weekOf(visitor).filter({ hasText: FIRST })).toContainText(NOTICE);

  // The day after its last day, the notice is gone from the site by itself, and the lesson is back.
  await wednesday.last().getByRole("button", { name: `تعديل ${FIRST} (الأربعاء)` }).click();
  await form.getByLabel("آخر يوم للتنبيه").fill(dayFromToday(-1));
  await save.click();
  await expect(wednesday.last()).toContainText("التنبيه انتهى");
  await visitor.goto("/schedule");
  await expect(lessons).toHaveCount(2);
  await expect(lessons.last()).not.toContainText("ملغي");
  await expect(visitor.getByText(NOTICE)).toHaveCount(0);

  // The week is as it was for the specs that follow.
  for (const title of [FIRST, SECOND]) {
    await admin.getByRole("button", { name: `حذف ${title} (الأربعاء)` }).click();
    await admin.getByRole("dialog").getByRole("button", { name: "حذف" }).click();
    await expect(admin.getByRole("dialog")).toHaveCount(0);
  }
  await expect(entries).toHaveCount(6);
  await visitor.goto("/schedule");
  await expect(weekOf(visitor)).toHaveCount(5);
  await visitor.context().close();
});

test("the second of two admins on one lesson is told that it changed", async ({ context }) => {
  const [first, second] = [await signInWithSeededSession(context, ADMIN), await context.newPage()];
  const edit = { name: "تعديل خطبة الجمعة (الجمعة)" };
  for (const page of [first, second]) {
    await page.goto("/admin/settings?tab=schedule");
    await page.getByRole("button", edit).click();
  }
  const note = "بتترفع في المحاضرات المتفرقة";
  await first.getByLabel("ملاحظة قصيرة").fill("ملاحظة الأول");
  await first.getByRole("button", { name: "حفظ" }).click();
  await expect(first.getByTestId("notice")).toHaveText("اتحفظ التعديل.");
  await second.getByLabel("ملاحظة قصيرة").fill("ملاحظة الثاني");
  await second.getByRole("button", { name: "حفظ" }).click();
  await expect(second.getByTestId("notice").getByRole("button", { name: "حدّث الصفحة" })).toBeVisible();

  await first.getByRole("button", edit).click();
  await expect(first.getByLabel("ملاحظة قصيرة")).toHaveValue("ملاحظة الأول");
  await first.getByLabel("ملاحظة قصيرة").fill(note);
  await first.getByRole("button", { name: "حفظ" }).click();
  await expect(first.getByTestId("notice")).toHaveText("اتحفظ التعديل.");
});

test("a student and a signed-out visitor cannot change the schedule", async ({ context, page: visitor }) => {
  const student = await signInWithSeededSession(context, STUDENT);
  await student.goto("/admin/settings?tab=schedule");
  await expect(student.getByRole("heading", { name: "هذه الصفحة للأدمن فقط" })).toBeVisible();
  const add = (page: Page) =>
    page.evaluate(async () => {
      const session = await (await fetch("/api/v1/session")).json();
      const response = await fetch("/api/v1/admin/schedule", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrf_token ?? "" },
        body: JSON.stringify({ weekday: 5, time_text: "بعد العصر", title: "درس من غير إذن" }),
      });
      return response.status;
    });
  expect(await add(student)).toBe(403);
  await context.clearCookies();
  await visitor.goto("/schedule");
  expect(await add(visitor)).toBe(401);
  await visitor.reload();
  await expect(weekOf(visitor)).toHaveCount(5);
});
