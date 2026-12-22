import fs from "fs";
import { expect, test } from "@playwright/test";
import { addLesson, createSeries, fixture } from "./admin-content";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/** US3 — five recordings at once, one of them matched by hand (T038; quickstart §4). */

const LESSONS = ["الأول", "الثاني", "الثالث", "الرابع", "الخامس"];

test("dropped recordings go to their lessons after the admin confirms", async ({ context }) => {
  test.setTimeout(120_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 1440, height: 900 });
  await createSeries(page, "سلسلة الرفع بالجملة");
  for (const lesson of LESSONS) await addLesson(page, `درس الجملة ${lesson}`);
  await page.getByRole("link", { name: "رفع ملفات صوت بالجملة" }).click();

  const audio = fs.readFileSync(fixture("silent-3s.mp3")).toString("base64");
  const names = ["درس 01.mp3", "درس ٢.mp3", "lesson-3.mp3", "درس 04.mp3", "بدون رقم.mp3"];
  const dropped = await page.evaluateHandle(
    ({ audio, names }) => {
      const bytes = Uint8Array.from(atob(audio), (char) => char.charCodeAt(0));
      const transfer = new DataTransfer();
      for (const name of names) transfer.items.add(new File([bytes], name, { type: "audio/mpeg" }));
      return transfer;
    },
    { audio, names },
  );
  await page.getByTestId("drop-zone").dispatchEvent("drop", { dataTransfer: dropped });

  const table = page.getByTestId("bulk-table");
  const row = (name: string) => table.getByRole("row").filter({ hasText: name });
  await expect(table.locator('[data-state="matched"]')).toHaveCount(4);
  await expect(row("بدون رقم.mp3")).toContainText("مش مطابق");
  await expect(page.getByTestId("bulk-status")).toContainText("4 من 5 ملف جاهزين للرفع.");

  // The same lesson for two files stops the confirming until the admin decides.
  const byHand = page.getByLabel("درس الملف بدون رقم.mp3");
  await byHand.selectOption({ label: "4 · درس الجملة الرابع" });
  await expect(table.locator('[data-state="conflict"]')).toHaveCount(2);
  await expect(page.getByRole("button", { name: "ارفع 3 ملف" })).toBeDisabled();
  await byHand.selectOption({ label: "5 · درس الجملة الخامس" });

  await page.getByRole("button", { name: "ارفع 5 ملف" }).click();
  await expect(page.getByTestId("bulk-status")).toHaveText("اترفع 5 ملف واتسجلوا على دروسهم.", { timeout: 60_000 });
  await page.getByRole("link", { name: "ارجع للسلسلة" }).click();
  const lessons = page.getByTestId("lessons-table");
  await expect(lessons.getByRole("row").filter({ hasText: "(مرفوع)" })).toHaveCount(5);
  await expect(lessons.getByRole("row").filter({ hasText: "درس الجملة الخامس" })).toContainText("بدون رقم.mp3");

  // US3, scenario 3: a lesson with audio says so, and can be skipped.
  await page.getByRole("link", { name: "رفع ملفات صوت بالجملة" }).click();
  await page.getByTestId("drop-zone").locator('input[type="file"]').setInputFiles(fixture("silent-3s.mp3"));
  await expect(page.getByTestId("match-state")).toHaveText("هيستبدل الصوت الحالي");
  await page.getByLabel("درس الملف silent-3s.mp3").selectOption({ label: "تخطّي الملف" });
  await expect(page.getByTestId("match-state")).toHaveText("متخطّي");
});

test("a file that fails is tried again alone, and the others are done", async ({ context }) => {
  test.setTimeout(90_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة إعادة الرفع");
  await addLesson(page, "درس الإعادة الأول");
  await addLesson(page, "درس الإعادة الثاني");
  await page.goto(`${page.url()}/bulk-audio`);
  const buffer = fs.readFileSync(fixture("silent-3s.mp3"));
  await page
    .getByTestId("drop-zone")
    .locator('input[type="file"]')
    .setInputFiles([
      { name: "1.mp3", mimeType: "audio/mpeg", buffer },
      { name: "2.mp3", mimeType: "audio/mpeg", buffer: fs.readFileSync(fixture("silent-60s.mp3")) },
    ]);

  // The first lesson's save is refused once, as when the connection drops at that moment.
  let refusals = 0;
  await page.route("**/api/v1/admin/items/*", async (route) => {
    const first = route.request().method() === "PATCH" && refusals === 0;
    if (first) refusals += 1;
    await (first ? route.abort() : route.continue());
  });
  await page.getByRole("button", { name: "ارفع 2 ملف" }).click();
  await expect(page.getByTestId("bulk-status")).toHaveText(
    "اترفع 1 ملف واتسجلوا على دروسهم. 1 ملف ماكملش. جرّبهم تاني من الجدول.",
    { timeout: 45_000 },
  );
  await page.getByRole("button", { name: "حاول تاني" }).click();
  await expect(page.getByTestId("bulk-status")).toHaveText("اترفع 2 ملف واتسجلوا على دروسهم.");
});
