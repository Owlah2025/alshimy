import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { moveQuestion } from "../questions";
import { NAWAWI } from "./pages";
import { expect, test } from "./test";

/**
 * 006, US2 — the private page of a question (Track artboard; D2, D6 to D8; FR-009, FR-010). Each test asks with an address
 * of its own; with those of `ask.spec.ts` they stay under the twenty of one network.
 */
test.describe.configure({ mode: "serial" });
test.use({ viewport: { width: 390, height: 844 } });

const QUESTION = "سؤال تجريبي عن الجمع بين الصلاتين\nوالسفر قصير";
const NAME = "سائل تجريبي";

type Track = { address: string; code: string };

/** Asks through the form, and stays on the page it leads to. */
async function ask(page: Page, address: string, by: "البريد الإلكتروني" | "تليجرام" = "البريد الإلكتروني"): Promise<Track> {
  await page.goto("/ask");
  await page.getByRole("textbox", { name: "البريد الإلكتروني" }).fill(address);
  await page.getByRole("textbox", { name: "الاسم" }).fill(NAME);
  await page.getByRole("textbox", { name: "سؤالك" }).fill(QUESTION);
  await page.getByRole("radio", { name: by }).check();
  await page.getByRole("button", { name: "إرسال السؤال" }).click();
  await page.waitForURL(/\/ask\/track\/[\w-]+#left=\d$/);
  await expect(page.getByTestId("track-code")).toBeVisible();
  return { address: new URL(page.url()).pathname, code: (await page.getByTestId("track-code").innerText()).match(/Q-[2-9A-Z]{5}/)![0] };
}

/** The asker comes back to the page, which was open all the time. */
async function seenAgain(page: Page) {
  const asked = page.waitForResponse((response) => response.url().endsWith("/api/v1/question-track"));
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await asked;
}

async function expectAccessible(page: Page, label: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${colorScheme}`).toEqual([]);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
}

const step = (page: Page) => page.getByTestId("track-steps").locator('[aria-current="step"]');
const state = (page: Page) => page.getByTestId("answer-state");
const answerCard = (page: Page) => page.getByTestId("answer");
const recording = (page: Page) => page.getByRole("group", { name: "تسجيل الرد" });
const playing = (page: Page, sound: string) => page.locator(sound).evaluate((audio: HTMLAudioElement) => !audio.paused && audio.currentTime > 0);
const LESSON_SOUND = 'audio[data-testid="audio"]';
const ANSWER_SOUND = '[data-testid="answer-player"] audio';

test("after sending, the page is really loaded, with its own headers and nothing of Cloudflare", async ({ page }) => {
  const loads: string[] = [];
  page.on("request", (request) => request.isNavigationRequest() && loads.push(new URL(request.url()).pathname));
  const { address } = await ask(page, "loaded@example.com");
  expect(loads).toEqual(["/ask", address]);
  await expect(page.getByText("سؤالك وصل")).toBeVisible();
  await expect(page.getByText("باقي لك سؤال واحد النهارده")).toBeVisible();
  expect(await page.evaluate(() => [...document.scripts].map(({ src }) => src).filter((src) => src && !src.startsWith(location.origin)))).toEqual([]);
  expect(await page.evaluate(() => "turnstile" in window)).toBe(false);

  const answer = await page.request.get(address);
  expect(answer.headers()["referrer-policy"]).toBe("no-referrer");
  expect(answer.headers()["x-robots-tag"]).toBe("noindex, nofollow");
  expect(answer.headers()["cache-control"]).toContain("no-store");
  const html = await answer.text();
  expect(html).toContain("<title>متابعة السؤال · ");
  expect(html).toMatch(/<meta name="robots" content="noindex, nofollow"/);
  expect(html).not.toMatch(/سؤال تجريبي|سائل|loaded@|og:|twitter:|name="description"/);

  // A reload is the same page, and what was said after sending is still there.
  await page.reload();
  await expect(page.getByText("باقي لك سؤال واحد النهارده")).toBeVisible();
  await expect(page.locator("body")).not.toContainText(NAME);
  await expect(page.locator("body")).not.toContainText("loaded@");
});

test("the page goes through every state while it stays open", async ({ page }) => {
  test.setTimeout(120_000);
  const { code } = await ask(page, "states@example.com", "تليجرام");
  await expect(step(page)).toHaveText("تم الاستلام");
  await expect(page.getByTestId("asked")).toHaveText(QUESTION);
  await expect(state(page)).toHaveText("لسه مفيش رد. أول ما الرد يجهز هيوصلك على الإيميل، وهتلاقيه هنا كمان.");
  const connect = page.getByRole("link", { name: "اربط تليجرام" });
  await expect(connect).toHaveAttribute("href", /^https:\/\/t\.me\/alshimy_example_bot\?start=[\w-]{32}$/);
  await expect(page.getByText("اضغط Start في البوت عشان يوصلك الرد")).toBeVisible();
  await expectAccessible(page, "received");

  // The bot opens beside the page, and is not told where the asker comes from.
  await page.context().route("https://t.me/**", (route) => route.fulfill({ contentType: "text/html", body: "<title>t.me</title>" }));
  const [bot] = await Promise.all([page.context().waitForEvent("page"), connect.click()]);
  const opened = await bot.waitForEvent("domcontentloaded").then(() => bot.evaluate(() => [document.referrer, String(window.opener)]));
  expect(opened).toEqual(["", "null"]);
  await bot.close();
  // Start is pressed. The page finds it out without being touched.
  moveQuestion(code, "linked");
  await expect(page.getByText("تم الربط مع بوت الشيخ الشيمي. الرد هيوصلك هناك.")).toBeVisible({ timeout: 15_000 });
  await expect(connect).toHaveCount(0);
  await expect(state(page)).toHaveText("لسه مفيش رد. أول ما الرد يجهز هيوصلك على تليجرام، وهتلاقيه هنا كمان.");

  moveQuestion(code, "drafted");
  await seenAgain(page);
  await expect(step(page)).toHaveText("قيد الإجابة");
  await expect(page.getByText("[مسودة الرد]")).toHaveCount(0);

  moveQuestion(code, "answered");
  await seenAgain(page);
  await expect(step(page)).toHaveText("تمت الإجابة");
  await expect(page.getByRole("heading", { name: /^رد الشيخ · \d+ / })).toBeVisible();
  await expect(answerCard(page)).toContainText("[نص رد الشيخ]");
  await expect(page.getByRole("link", { name: /الحديث الثالث: بني الإسلام على خمس/ })).toContainText("شرح الأربعين النووية · من الدقيقة 12:40");
  await expect(recording(page).getByText("1:48")).toBeVisible();
  await expect(state(page)).toBeEmpty();
  // What was said after sending is over.
  await expect(page.getByText("سؤالك وصل")).toHaveCount(0);
  await expectAccessible(page, "answered");

  moveQuestion(code, "corrected");
  await seenAgain(page);
  await expect(answerCard(page)).toContainText("[نص رد الشيخ بعد التعديل]");
  await expect(answerCard(page)).toContainText(/اتعدّل يوم \d+ /);
  await expect(recording(page)).toHaveCount(0);
  await expect(state(page)).toHaveText("الرد هنا. ماقدرناش نوصّله على الإيميل.");
  await expect(page.getByText(/تم الربط/)).toHaveCount(0);
  await expectAccessible(page, "not delivered");

  // Deleted while it is open: the same words as for a link that never was one.
  moveQuestion(code, "deleted");
  await seenAgain(page);
  await expect(page.getByTestId("unknown-link")).toContainText("مفيش سؤال بالرابط ده. اتأكد إنك نسخته كله.");
  await expect(page.locator("body")).not.toContainText("[نص رد الشيخ");
});

test("a closed question says why", async ({ page }) => {
  const { code } = await ask(page, "closed@example.com");
  moveQuestion(code, "closed");
  await page.reload();
  await expect(step(page)).toHaveText("اتقفل");
  await expect(state(page)).toHaveText("السؤال اتقفل: مش واضح كفاية. تقدر تبعته تاني بتفاصيل أكتر.");
  await expect(page.getByText("سؤالك وصل")).toHaveCount(0);
  await expectAccessible(page, "closed");
});

test("the code and the link are copied, the link without what was said after sending", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  const { address, code } = await ask(page, "copied@example.com");
  const clipboard = () => page.evaluate(() => navigator.clipboard.readText());
  const card = page.getByTestId("track-code");
  await card.getByRole("button", { name: "انسخ الرابط" }).click();
  await expect(card.getByRole("button", { name: "اتنسخ" })).toBeVisible();
  expect(await clipboard()).toBe(new URL(address, page.url()).href);
  await card.getByRole("button", { name: "انسخ رقم السؤال" }).click();
  expect(await clipboard()).toBe(code);
  await expect(card.getByRole("button", { name: "انسخ الرابط" })).toBeVisible();

  // A browser that refuses: the link stands there to be copied by hand.
  await page.evaluate(() => Object.defineProperty(navigator, "clipboard", { value: undefined, configurable: true }));
  await card.getByRole("button", { name: "انسخ الرابط" }).click();
  await expect(card.getByRole("textbox", { name: "انسخ الرابط" })).toHaveValue(new URL(address, page.url()).href);
  await expectAccessible(page, "not copied");
});

test("a link that opens nothing says so, whatever is wrong with it", async ({ page }) => {
  const asked: (string | undefined)[] = [];
  page.on("request", (request) => request.url().includes("question-track") && asked.push(request.headers()["x-tracking-token"]));
  for (const token of ["A".repeat(43), "short", encodeURIComponent("رابط")]) {
    const response = await page.goto(`/ask/track/${token}`);
    expect(response?.status(), token).toBe(200);
    await expect(page.getByTestId("unknown-link"), token).toBeVisible();
  }
  // Arabic letters cannot stand in a header, so nobody is asked.
  expect(asked).toEqual(["A".repeat(43), "short"]);
  await expectAccessible(page, "unknown");
  await page.getByRole("link", { name: "اسأل الشيخ" }).first().click();
  await expect(page).toHaveURL(/\/ask$/);

  // And when nobody answers, trying again helps.
  await page.route("**/api/v1/question-track", (route) => route.abort());
  await page.goto(`/ask/track/${"A".repeat(43)}`);
  await expect(page.getByRole("main").getByRole("alert")).toContainText("مقدرناش نوصل للسيرفر");
  await page.unroute("**/api/v1/question-track");
  await page.getByRole("button", { name: "حاول تاني" }).click();
  await expect(page.getByTestId("unknown-link")).toBeVisible();
});

test("the recording takes the turn from a lesson, and a lesson takes it back", async ({ page, context }) => {
  test.setTimeout(90_000);
  const { address, code } = await ask(page, "heard@example.com", "تليجرام");
  moveQuestion(code, "linked");
  moveQuestion(code, "drafted");
  moveQuestion(code, "answered");
  // The lesson goes on in the small player while the asker opens the private page in another tab.
  await page.goto(`/series/${NAWAWI.slug}/5`);
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => playing(page, LESSON_SOUND)).toBe(true);
  const other = await context.newPage();
  const fetched: string[] = [];
  other.on("request", (request) => request.url().includes("question-track/voice") && fetched.push(request.headers()["range"] ?? "whole"));
  await other.goto(address);
  await expect(recording(other)).toBeVisible();
  expect(fetched).toEqual([]);
  await recording(other).getByRole("button", { name: "تشغيل" }).click();
  await expect.poll(() => playing(other, ANSWER_SOUND)).toBe(true);
  expect(fetched).toEqual(["whole"]);
  await expect.poll(() => playing(page, LESSON_SOUND)).toBe(false);

  // Its line moves it, and the lesson's place on the lock screen is its own now.
  await recording(other).getByRole("slider").press("End");
  await expect.poll(() => other.locator(ANSWER_SOUND).evaluate((audio: HTMLAudioElement) => audio.currentTime)).toBeGreaterThan(105);
  await expect(recording(other).getByTestId("answer-position")).toHaveText(/^1:4[78]$/);
  expect(await other.evaluate(() => navigator.mediaSession.metadata?.title)).toBe("تسجيل الرد");

  // In the same tab: the small player holds the lesson, and each stops the other.
  await other.getByTestId("player-slot").getByRole("button", { name: "تشغيل" }).click();
  await expect.poll(() => playing(other, LESSON_SOUND)).toBe(true);
  await expect.poll(() => playing(other, ANSWER_SOUND)).toBe(false);
  expect(await other.evaluate(() => navigator.mediaSession.metadata?.title)).not.toBe("تسجيل الرد");
  await recording(other).getByRole("slider").press("Home");
  await recording(other).getByRole("button", { name: "تشغيل" }).click();
  await expect.poll(() => playing(other, ANSWER_SOUND)).toBe(true);
  await expect.poll(() => playing(other, LESSON_SOUND)).toBe(false);
  expect(fetched).toEqual(["whole"]);

  // Leaving the page ends it, and nothing remembers it.
  await other.getByTestId("bottom-nav").getByRole("link", { name: "السلاسل" }).click();
  await expect(other).toHaveURL(/\/series$/);
  expect(await other.evaluate(() => JSON.stringify(localStorage))).not.toContain("answer");
});

test("coming back with the form's page still open loads the private page for itself", async ({ page }) => {
  const { address } = await ask(page, "back@example.com");
  await page.getByRole("link", { name: "رجوع لاسأل الشيخ" }).click();
  await expect(page).toHaveURL(/\/ask$/);
  await page.getByRole("textbox", { name: "البريد الإلكتروني" }).fill("again@example.com");
  await expect.poll(() => page.evaluate(() => [...document.scripts].some(({ src }) => src.includes("turnstile")))).toBe(true);
  page.once("dialog", (dialog) => void dialog.accept());
  await page.goBack();
  await expect(page).toHaveURL(new RegExp(address));
  await expect(page.getByTestId("asked")).toBeVisible();
  expect(await page.evaluate(() => [...document.scripts].some(({ src }) => src.includes("turnstile")))).toBe(false);
});
