import { expect, test, type Page } from "@playwright/test";
import { addLesson, createSeries, lessonPanel, saveLesson, uploadInto } from "../admin-content";
import { CHANNEL, MAIN_PLAYLIST, playlistLink } from "../youtube";

/**
 * The part of the rehearsal that needs a browser (spec 009, quickstart A5). `deploy/test/rehearsal.sh` starts
 * it against a site that runs as on the server, behind a made-up Cloudflare. It is `test` of Playwright itself:
 * here Cloudflare's own script is loaded, with its published test keys.
 */
const EMAIL = process.env.REHEARSAL_EMAIL!;
const FIRST_PASSWORD = process.env.REHEARSAL_FIRST_PASSWORD!;
const PASSWORD = process.env.REHEARSAL_PASSWORD!;

async function signIn(page: Page, password: string) {
  await page.goto("/auth/login");
  await page.locator("#email").fill(EMAIL);
  await page.locator("#password").fill(password);
  await page.getByRole("button", { name: "دخول", exact: true }).click();
}

test("sign-in: the first sign-in asks for a new password, and only the new one works then", async ({ page }) => {
  test.setTimeout(120_000);
  await signIn(page, FIRST_PASSWORD);
  await expect(page).toHaveURL(/\/auth\/password-change/, { timeout: 40_000 });
  await page.getByTestId("password-change-current").fill(FIRST_PASSWORD);
  await page.getByTestId("password-change-new").fill(PASSWORD);
  await page.getByTestId("password-change-confirm").fill(PASSWORD);
  await page.getByTestId("password-change-submit").click();
  await expect(page).not.toHaveURL(/password-change/, { timeout: 40_000 });

  await page.context().clearCookies();
  await signIn(page, PASSWORD);
  await expect(page).toHaveURL(/\/admin/, { timeout: 40_000 });
});

test("upload: a recording, a PDF and a cover from the browser, and a visitor hears the lesson", async ({ page, browser }) => {
  test.setTimeout(240_000);
  await signIn(page, PASSWORD);
  await expect(page).toHaveURL(/\/admin/, { timeout: 40_000 });

  // A new site has no علم.
  await page.goto("/admin/series?tab=taxonomy");
  const terms = page.getByTestId("terms-categories");
  await terms.getByLabel("اسم العلم").fill("علم البروفة");
  await terms.getByRole("button", { name: "إضافة علم" }).click();
  await expect(terms.getByRole("listitem").filter({ hasText: "علم البروفة" })).toBeVisible();

  await createSeries(page, "سلسلة البروفة", "علم البروفة");
  const form = page.getByTestId("series-form");
  await uploadInto(form.getByTestId("series-cover"), "cover.png");
  await uploadInto(form.getByTestId("series-matn"), "one-page.pdf");
  await form.getByLabel("النشر").selectOption("published");
  await form.getByRole("button", { name: "حفظ السلسلة" }).click();
  await expect(form.getByTestId("notice")).toHaveText("اتحفظت السلسلة.");

  await addLesson(page, "درس البروفة");
  const panel = lessonPanel(page);
  await uploadInto(panel.getByTestId("lesson-audio"), "silent-3s.mp3");
  await panel.getByLabel("النشر").selectOption("published");
  await saveLesson(page);
  await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");

  const visitor = await (await browser.newContext()).newPage();
  await expect(async () => {
    await visitor.goto("/series");
    await visitor.getByRole("link", { name: /سلسلة البروفة/ }).first().click({ timeout: 2_000 });
  }).toPass({ timeout: 90_000 });
  // The file comes from the public address, through the made-up Cloudflare.
  const asked = visitor.waitForRequest((request) => request.url().startsWith("https://media.alshimy.com/") && request.url().endsWith(".mp3"));
  await visitor.getByRole("link", { name: /درس البروفة/ }).first().click();
  await visitor.getByRole("button", { name: "تشغيل", exact: true }).first().click();
  const file = await asked;
  expect((await file.response())?.ok()).toBe(true);
});

test("film: a film of ours is uploaded, prepared on the server, and a visitor watches it", async ({ page, browser }) => {
  test.setTimeout(600_000);
  await signIn(page, PASSWORD);
  await expect(page).toHaveURL(/\/admin/, { timeout: 40_000 });
  await createSeries(page, "سلسلة فيديو البروفة", "علم البروفة");
  const form = page.getByTestId("series-form");
  await form.getByLabel("النشر").selectOption("published");
  await form.getByRole("button", { name: "حفظ السلسلة" }).click();
  await expect(form.getByTestId("notice")).toHaveText("اتحفظت السلسلة.");

  await addLesson(page, "درس فيديو البروفة");
  const panel = lessonPanel(page);
  await panel.getByRole("radio", { name: "فيديو مرفوع" }).check();
  const box = panel.getByTestId("own-video");
  await box.locator('input[type="file"]').setInputFiles(process.env.REHEARSAL_FILM!);
  await expect(box).toHaveAttribute("data-state", "ready", { timeout: 420_000 });
  await panel.getByLabel("النشر").selectOption("published");
  await saveLesson(page);
  await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");

  // The pieces come from another address than the page, and the browser lets the page read them only by the rule
  // of `deploy/r2/cors-public.json`.
  const visitor = await (await browser.newContext()).newPage();
  await expect(async () => {
    await visitor.goto(`/series/${encodeURIComponent("سلسلة-فيديو-البروفة")}/1`);
    await visitor.getByRole("button", { name: "شغّل الفيديو" }).click({ timeout: 2_000 });
  }).toPass({ timeout: 90_000 });
  const video = visitor.getByTestId("video-panel").locator("video");
  await expect.poll(() => video.evaluate((element: HTMLVideoElement) => element.currentTime), { timeout: 45_000 }).toBeGreaterThan(2);
  await visitor.getByRole("tab", { name: "صوت فقط" }).click();
  await expect.poll(() => visitor.getByTestId("audio").evaluate((element: HTMLAudioElement) => element.currentTime), { timeout: 20_000 }).toBeGreaterThan(3);
});

test("youtube: a playlist becomes a series, and the players of YouTube and Facebook may show on the site", async ({ page, browser }) => {
  test.setTimeout(240_000);
  // The API's YouTube is the one of the made-up world. The players are answered here: nobody asks the real ones.
  const players = /^https:\/\/([a-z0-9-]+\.)*(youtube|youtube-nocookie|facebook)\.com\//;
  const other = await browser.newContext();
  for (const context of [page.context(), other]) {
    await context.route(players, (route) => route.fulfill({ contentType: "text/html; charset=utf-8", body: "<!doctype html><title>player</title><p>مشغّل البروفة</p>" }));
  }
  await signIn(page, PASSWORD);
  await expect(page).toHaveURL(/\/admin/, { timeout: 40_000 });

  await page.goto("/admin/settings?tab=channels");
  await page.getByLabel("قناة يوتيوب").fill(CHANNEL);
  await page.getByRole("button", { name: "حفظ التغييرات" }).click();
  await expect(page.getByTestId("notice")).toHaveText("اتحفظت التغييرات.");

  await page.goto("/admin/import");
  await page.getByLabel("رابط الـplaylist").fill(playlistLink(MAIN_PLAYLIST));
  await page.getByRole("button", { name: "اعرض الفيديوهات" }).click();
  const settings = page.getByTestId("playlist-settings");
  await settings.getByLabel("العلم").selectOption({ label: "علم البروفة" });
  await settings.getByRole("button", { name: "استورد 24 درس" }).click();
  await expect(page.getByTestId("playlist-done")).toContainText("اتعملت السلسلة: 24 درس منشور");

  // A frame that the site's own headers refuse stays without these words.
  const visitor = await other.newPage();
  await visitor.goto(`/series/${encodeURIComponent("سلسلة-تجريبية")}/1`);
  await expect(visitor.getByRole("heading", { level: 1 })).toContainText("درس تجريبي 1");
  await visitor.getByRole("button", { name: "شغّل الفيديو" }).first().click();
  await expect(visitor.frameLocator("iframe").getByText("مشغّل البروفة")).toBeVisible();

  await page.goto("/admin/live");
  await page.getByRole("radio", { name: "فيسبوك", exact: true }).check();
  await page.getByLabel("رابط البث").fill("https://www.facebook.com/testpage/videos/1234567890");
  await page.getByRole("button", { name: "ابدأ البث على الموقع" }).click();
  await expect(page.getByTestId("manual-on")).toBeVisible();
  await visitor.goto("/");
  await visitor.getByRole("button", { name: "شاهد البث المباشر" }).click();
  await expect(visitor.getByTestId("hero").frameLocator("iframe").getByText("مشغّل البروفة")).toBeVisible();
  await page.getByRole("button", { name: "أوقف البث" }).click();
  await expect(page.getByTestId("notice")).toHaveText("البث اليدوي وقف.");
  await other.close();
});
