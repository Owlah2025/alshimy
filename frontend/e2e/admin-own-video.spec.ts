import fs from "node:fs";
import AxeBuilder from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "./test";
import { addLesson, createSeries, fixture, lessonPanel, lessonRow, saveLesson } from "./admin-content";
import { makeFilm, whileTheWorkerStands } from "./films";
import { expectNoPartTwice, heldWhenChosenAgain, partOf } from "./parts";
import { ADMIN, SEEDED_ITEM_ID } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/**
 * US1 of spec 005 — a film goes into its lesson from the browser, whatever happens to the line, the tab
 * or the page (scenarios 1–7, SC-001, SC-002). The storage is the local one.
 */

const PART = 8 * 1024 * 1024;
/** Twelve parts, three at a time: some are still to come when the tab is closed. */
const FILM_MB = 96;

const box = (page: Page): Locator => lessonPanel(page).getByTestId("own-video");
const line = (page: Page): Locator => page.getByTestId("upload-line");
const choose = (page: Page, file: string) => box(page).locator('input[type="file"]').setInputFiles(file);
const openBox = (page: Page) => lessonPanel(page).getByRole("radio", { name: "فيديو مرفوع" }).check();
/** The state, and under it the length. */
const READY = "مرفوع · جاهز1 د";
/** The columns are number, title (a row heading), video, sound and state. */
const videoCell = (page: Page, title: string) => lessonRow(page, title).getByRole("cell").nth(1);

/** A line whose speed and cuts the test decides, and the parts that arrived over it. */
async function connectionOf(page: Page) {
  const network = await page.context().newCDPSession(page);
  await network.send("Network.enable");
  const set = (offline: boolean, megabytesASecond: number) =>
    network.send("Network.emulateNetworkConditions", {
      offline,
      latency: 20,
      downloadThroughput: -1,
      uploadThroughput: megabytesASecond * 1024 * 1024,
    });
  const arrived: string[] = [];
  page.on("response", (response) => {
    const part = partOf(response.url());
    if (part && response.request().method() === "PUT" && response.ok()) arrived.push(part);
  });
  return {
    arrived,
    cut: () => set(true, 1),
    speed: (megabytesASecond: number) => set(false, megabytesASecond),
    parts: (count: number) => expect.poll(() => arrived.length, { timeout: 90_000 }).toBeGreaterThanOrEqual(count),
  };
}

test("a film arrives over a cut line, other pages and a closed tab, and no part twice", async ({ context }, testInfo) => {
  test.setTimeout(300_000);
  const film = makeFilm(testInfo.outputPath("درس تجريبي 1.mp4"), { megabytes: FILM_MB });
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة بفيديو مرفوع");
  await addLesson(page, "درس من غير اسم");
  const panel = lessonPanel(page);

  await test.step("the open box is no edit, and the lesson is saved beside it", async () => {
    await expect(panel.getByRole("radio", { name: "بدون فيديو" })).toBeChecked();
    await openBox(page);
    await expect(box(page)).toContainText("اسحب ملف الفيديو هنا أو اختاره. MP4 أو MOV، لحد 4 جيجا و4 ساعات.");
    const saved = page.waitForRequest((request) => request.method() === "PATCH");
    await panel.getByLabel("العنوان", { exact: true }).fill("درس تجريبي");
    await saveLesson(page);
    await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");
    expect((await saved).postDataJSON()).toEqual({ title: "درس تجريبي" });
    await expect(panel.getByRole("radio", { name: "فيديو مرفوع" })).toBeChecked();
  });

  const connection = await connectionOf(page);
  await connection.speed(2);
  await choose(page, film);
  await expect(box(page)).toHaveAttribute("data-state", "sending");
  await expect(box(page)).toContainText("متقفلش المتصفح لحد ما الرفع يخلص.");
  await expect(box(page)).toContainText("الدرس مش هينفع يتنشر قبل ما الفيديو يجهز.");
  await expect(videoCell(page, "درس تجريبي")).toHaveText("بيترفع");
  await expect(lessonRow(page, "درس تجريبي").getByRole("cell").nth(2)).toHaveText("هيتعمل بعد المعالجة");
  const lessonURL = page.url();

  await test.step("other pages do not stop it, and the site opens beside it", async () => {
    await page.getByTestId("admin-sidebar").getByRole("link", { name: "الإعدادات" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "الإعدادات" })).toBeVisible();
    await expect(line(page)).toContainText("درس تجريبي 1.mp4");
    await expect(line(page)).toHaveAttribute("data-status", "sending");
    const site = context.waitForEvent("page");
    await page.getByRole("link", { name: "عرض الموقع" }).click();
    await (await site).close();
    await page.getByRole("link", { name: "المديرين" }).click();
    await page.getByRole("button", { name: "خروج من كل الأجهزة" }).click();
    await expect(page.getByRole("dialog")).toContainText("وفيه فيديو لسه بيترفع هيقف.");
    await page.getByTestId("confirm-cancel").click();
  });

  await test.step("a minute without a line", async () => {
    await connection.parts(1);
    await connection.cut();
    // The three parts of one go end almost together: an answer may still be on its way.
    await page.waitForTimeout(1_000);
    const before = connection.arrived.length;
    expect(before).toBeLessThan(FILM_MB / 8);
    await page.waitForTimeout(61_000);
    expect(connection.arrived.length).toBe(before);
    await expect(line(page)).toHaveAttribute("data-status", "sending");
    await connection.speed(2);
    await connection.parts(before + 1);
    // Slow enough that the film is not over before the tab is closed.
    await connection.speed(0.25);
  });

  let first: string[] = [];
  let held: string[] = [];
  await test.step("the tab is closed, and the same file goes on in a new one", async () => {
    await line(page).getByRole("link", { name: "افتح الدرس" }).click();
    await expect(panel.getByRole("radio", { name: "فيديو مرفوع" })).toBeChecked();
    await connection.cut();
    await page.waitForTimeout(500);
    expect(connection.arrived.length).toBeLessThan(FILM_MB / 8);
    // Still slow, so that the old tab does not send the rest while it is closed.
    await connection.speed(0.25);
    page.once("dialog", (dialog) => void dialog.accept());
    await page.goto(lessonURL.split("?")[0]);
    first = connection.arrived.splice(0);
    await connection.speed(20);
    await expect(line(page)).toHaveCount(0);
    await expect(box(page)).toHaveAttribute("data-state", "away");
    await expect(box(page)).toContainText("الرفع واقف. اختار نفس الملف «درس تجريبي 1.mp4» عشان يكمّل من مكانه. محفوظ لحد يوم");
    await expect(videoCell(page, "درس تجريبي")).toHaveText("الرفع واقف");

    const other = makeFilm(testInfo.outputPath("تاني.mp4"));
    await choose(page, other);
    await expect(box(page)).toContainText("ده مش نفس الملف.");
    held = await heldWhenChosenAgain(page, () => choose(page, film));
    await expect(line(page)).toContainText("اترفع. تجهيزه هيكمّل لوحده.", { timeout: 60_000 });
  });

  await test.step("it is checked, prepared and put into its lesson, and the page says so without a reload", async () => {
    await expect(box(page)).toHaveAttribute("data-state", "ready", { timeout: 90_000 });
    await expect(box(page)).toContainText("جاهز · 0:02 · بيشتغل بمشغّل الموقع · اتعمل منه ملف صوت تلقائي");
    await expect(videoCell(page, "درس تجريبي")).toHaveText(READY);
    await expect(lessonRow(page, "درس تجريبي").getByRole("cell").nth(2)).toHaveText("مستخرج تلقائي من الفيديو");
    await expect(line(page)).toHaveCount(0);
    // Every part that arrived was sent once; only what was in the air at a cut, at most 24 MB, went again.
    expectNoPartTwice((FILM_MB * 1024 * 1024) / PART, { first, held, second: connection.arrived });
  });

  await test.step("the next film stands beside it, and «شيل» takes only that one away, after a question", async () => {
    await whileTheWorkerStands(async () => {
      const question = page.getByRole("dialog");
      await box(page).getByRole("button", { name: "استبدال" }).click();
      await expect(question).toContainText("الفيديو الحالي هيفضل شغّال لحد ما الجديد يجهز");
      const chooser = page.waitForEvent("filechooser");
      await question.getByRole("button", { name: "اختار ملف" }).click();
      await (await chooser).setFiles(testInfo.outputPath("تاني.mp4"));
      await expect(box(page)).toHaveAttribute("data-state", "checking", { timeout: 30_000 });
      await expect(box(page)).toContainText("اترفع. بنتأكد من الملف… تقدر تقفل المتصفح.");
      await expect(videoCell(page, "درس تجريبي")).toContainText("بنتأكد منه");
      await box(page).getByRole("button", { name: "شيل" }).click();
      await expect(question).toContainText("تلغي الفيديو ده؟");
      await expect(question.getByRole("button")).toHaveText(["رجوع", "إلغاء الفيديو"]);
      await question.getByRole("button", { name: "رجوع" }).click();
      await expect(question).toHaveCount(0);
      await expect(box(page)).toHaveAttribute("data-state", "checking");
      await box(page).getByRole("button", { name: "شيل" }).click();
      await question.getByRole("button", { name: "إلغاء الفيديو" }).click();
      await expect(box(page)).toHaveAttribute("data-state", "ready");
    });
    await page.reload();
    await expect(panel.getByRole("radio", { name: "فيديو مرفوع" })).toBeChecked();
    await expect(box(page)).toContainText("درس تجريبي 1.mp4");
    await expect(videoCell(page, "درس تجريبي")).toHaveText(READY);
  });
});

test("a file that is no film is refused before a byte is sent", async ({ context }, testInfo) => {
  test.setTimeout(120_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة الملفات المرفوضة");
  await page.getByRole("button", { name: "إضافة درس" }).click();
  await openBox(page);
  await expect(lessonPanel(page)).toContainText("احفظ الدرس الأول، وبعدها ارفع الفيديو.");
  await lessonPanel(page).getByRole("radio", { name: "بدون فيديو" }).check();
  await addLesson(page, "درس الملفات");
  await openBox(page);

  const asked: string[] = [];
  page.on("request", (request) => {
    if (request.url().includes("/uploads") && request.method() === "POST") asked.push(request.url());
  });
  const make = (name: string, bytes: Buffer | string) => {
    const file = testInfo.outputPath(name);
    fs.writeFileSync(file, bytes);
    return file;
  };
  const large = makeFilm(testInfo.outputPath("كبير.mp4"));
  fs.truncateSync(large, 4 * 1024 ** 3 + 1);
  for (const [file, words] of [
    [make("a.mkv", "x"), "نوع الملف ده مش مقبول هنا."],
    [make("فاضي.mp4", ""), "الملف فاضي."],
    [make("كلام.mp4", "ده كلام مش فيديو، ومفيهوش حاجة تتعرض"), "الملف مش فيديو سليم."],
    [make("صوت.mov", fs.readFileSync(fixture("silent-3s.mp3"))), "الملف مش فيديو سليم."],
    [large, "الفيديو أكبر من 4 جيجا."],
  ]) {
    await choose(page, file);
    await expect(box(page).getByRole("alert")).toHaveText(words);
    await expect(box(page)).toHaveAttribute("data-state", "none");
  }
  expect(asked).toEqual([]);
  await expect(line(page)).toHaveCount(0);
});

test("giving up a film that waits for its turn takes what arrived of it too, and Back asks first", async ({ context }, testInfo) => {
  test.setTimeout(180_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة برفع واقف");
  await addLesson(page, "الأول");
  await addLesson(page, "التاني");
  const open = async (lesson: string) => {
    await lessonRow(page, lesson).getByRole("button", { name: lesson }).click();
    await expect(lessonPanel(page).getByLabel("العنوان", { exact: true })).toHaveValue(lesson);
  };
  // Into the panel from the menu of the site and by links only, so that Back leads out of it inside one page.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  const outside = await page.evaluate(() => history.length);
  await page.getByTestId("menu-button").click();
  await page.getByRole("link", { name: /لوحة التحكم/ }).click();
  await expect(page).toHaveURL(/\/admin/);
  // A link that is pressed before the page is ready would load a new page, and Back out of that one always asks.
  await page.waitForLoadState("networkidle");
  await page.evaluate(() => Object.assign(window, { sincePanel: true }));
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByTestId("admin-sidebar").getByRole("link", { name: "السلاسل والدروس" }).click();
  await page.getByRole("link", { name: "سلسلة برفع واقف" }).click();
  await open("الأول");
  await openBox(page);
  const connection = await connectionOf(page);
  await connection.speed(4);
  const first = makeFilm(testInfo.outputPath("واحد.mp4"), { megabytes: 40 });
  await choose(page, first);
  await connection.parts(1);

  await test.step("Back out of the panel asks, and staying keeps the upload going", async () => {
    expect(await page.evaluate(() => "sincePanel" in window), "still the page that the menu opened").toBe(true);
    const asked = page.waitForEvent("dialog");
    await page.evaluate((before) => void setTimeout(() => history.go(before - history.length)), outside);
    const question = await asked;
    expect(question.type()).toBe("beforeunload");
    await question.dismiss();
    await expect(box(page)).toHaveAttribute("data-state", "sending");
  });

  page.once("dialog", (dialog) => void dialog.accept());
  await page.reload({ waitUntil: "networkidle" });
  await open("الأول");
  await expect(box(page)).toHaveAttribute("data-state", "away");
  await connection.speed(1);
  await open("التاني");
  await openBox(page);
  await choose(page, makeFilm(testInfo.outputPath("اتنين.mp4"), { megabytes: 40 }));
  await expect(box(page)).toHaveAttribute("data-state", "sending");
  await open("الأول");
  await choose(page, first);
  await expect(box(page)).toHaveAttribute("data-state", "queued");
  await box(page).getByRole("button", { name: "إلغاء الرفع" }).click();
  await expect(page.getByRole("dialog")).toContainText("اللي اترفع هيتمسح.");
  await page.getByRole("dialog").getByRole("button", { name: "إلغاء الفيديو" }).click();
  await expect(box(page)).toHaveAttribute("data-state", "none");
  page.once("dialog", (dialog) => void dialog.accept());
  await page.reload();
  await expect(videoCell(page, "الأول")).toHaveText("مفيش لسه");
  await expect(videoCell(page, "التاني")).toHaveText("الرفع واقف");
});

test("two films go one after the other, and a stopped one holds the other", async ({ context }, testInfo) => {
  test.setTimeout(180_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة بفيديوهين");
  await addLesson(page, "الأول");
  await openBox(page);
  const connection = await connectionOf(page);
  await connection.speed(1);
  await choose(page, makeFilm(testInfo.outputPath("واحد.mp4"), { megabytes: 20 }));
  await expect(box(page)).toHaveAttribute("data-state", "sending");

  // A single item has the same box, on another page.
  await page.getByTestId("admin-sidebar").getByRole("link", { name: "السلاسل والدروس" }).click();
  await page.getByRole("link", { name: "مواد مفردة" }).click();
  await page.locator(`a[href="/admin/items/${SEEDED_ITEM_ID}"]`).click();
  await openBox(page);
  await choose(page, makeFilm(testInfo.outputPath("اتنين.mov")));
  await expect(box(page)).toHaveAttribute("data-state", "queued");
  await expect(box(page)).toContainText("هيترفع بعد «واحد.mp4».");
  await expect(line(page)).toContainText("1 من 2");

  await line(page).getByRole("button", { name: "وقّف" }).click();
  await expect(line(page)).toContainText("الرفع واقف");
  await expect(box(page)).toHaveAttribute("data-state", "queued");
  await line(page).getByRole("link", { name: "افتح الدرس" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "سلسلة بفيديوهين" })).toBeVisible();
  await expect(box(page)).toContainText(/الرفع واقف عند \d+%\. اللي اترفع محفوظ\./);

  await test.step("axe, with the box and the line, in both themes and on a phone", async () => {
    // The page came without a reload, and its title comes after it.
    await expect(page).toHaveTitle(/سلسلة بفيديوهين|السلاسل/);
    for (const colorScheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme });
      for (const viewport of [{ width: 390, height: 844 }, { width: 1440, height: 900 }]) {
        await page.setViewportSize(viewport);
        const result = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
        expect(result.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`)).toEqual([]);
        const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
        expect(overflow).toBeLessThanOrEqual(0);
      }
    }
  });

  // The film of the item goes before it is ready, so that the seeded data stays as other suites expect it.
  await whileTheWorkerStands(async () => {
    await connection.speed(50);
    await box(page).getByRole("button", { name: "كمّل الرفع" }).click();
    await expect(line(page)).toContainText("2 من 2", { timeout: 60_000 });
    await expect(line(page)).toContainText("اترفع. تجهيزه هيكمّل لوحده.");
    await expect(line(page)).toHaveCount(0, { timeout: 15_000 });

    await page.goto(`/admin/items/${SEEDED_ITEM_ID}`);
    await box(page).getByRole("button", { name: "شيل" }).click();
    await page.getByRole("button", { name: "إلغاء الفيديو" }).click();
    await expect(box(page)).toHaveAttribute("data-state", "none");
  });
});
