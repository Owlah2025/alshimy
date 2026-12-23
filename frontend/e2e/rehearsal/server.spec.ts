import { expect, test, type Page } from "@playwright/test";
import { addLesson, createSeries, lessonPanel, saveLesson, uploadInto } from "../admin-content";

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
  await page.getByRole("button", { name: "تسجيل الدخول" }).click();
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
