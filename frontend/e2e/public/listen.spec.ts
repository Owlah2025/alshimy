import type { Locator, Page } from "@playwright/test";
import { NAWAWI, TAWHID } from "./pages";
import { expect, test } from "./test";

/**
 * US2 — browse a series and listen on a phone (SC-001, FR-015–FR-018, FR-023; Lesson artboard). The
 * seeded sounds are silent files of the drawn lengths, so the element really plays.
 */
test.use({ viewport: { width: 390, height: 844 } });

const lesson = `/series/${NAWAWI.slug}/3`;

/** The one `<audio>` of the page. */
const sound = (page: Page): Locator => page.getByTestId("audio");
const position = (page: Page) => sound(page).evaluate((audio: HTMLAudioElement) => audio.currentTime);
const paused = (page: Page) => sound(page).evaluate((audio: HTMLAudioElement) => audio.paused);

async function openAudio(page: Page): Promise<void> {
  await page.goto(lesson);
  await page.getByRole("tab", { name: "صوت فقط" }).click();
  await expect(page.getByRole("button", { name: "تشغيل", exact: true })).toBeVisible();
}

test("from the series to the sound in three taps", async ({ page }) => {
  await page.goto("/series");
  await page.getByRole("link", { name: new RegExp(NAWAWI.title) }).click();
  // The fifth lesson has no video, so its player is there at once.
  await page.getByRole("link", { name: /الحديث الخامس/ }).click();
  await expect(page.getByRole("tab")).toHaveCount(0);
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => position(page)).toBeGreaterThan(0.5);
  await expect(page.getByRole("button", { name: "إيقاف مؤقت" })).toBeVisible();
});

test("from the front page to the sound in three taps", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: /باب فضل التوحيد/ }).click();
  await page.getByRole("tab", { name: "صوت فقط" }).click();
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => position(page)).toBeGreaterThan(0.5);
});

test("a lesson with a video opens on it, and asks nothing of YouTube before the press", async ({ page }) => {
  const asked: string[] = [];
  // The test must not depend on YouTube, nor visit it.
  await page.route(/youtube|ytimg|googlevideo/, (route) => {
    asked.push(route.request().url());
    return route.fulfill({ contentType: "text/html", body: "<title>player</title>" });
  });
  await page.goto(lesson, { waitUntil: "networkidle" });
  await expect(page.getByRole("tab", { name: "فيديو" })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("link", { name: "افتح على يوتيوب" })).toHaveAttribute("href", "https://www.youtube.com/watch?v=xxxxxxxxxxx");
  expect(asked).toEqual([]);
  await expect(page.locator("iframe")).toHaveCount(0);

  await page.getByRole("button", { name: "شغّل الفيديو" }).click();
  const frame = page.locator("iframe");
  await expect(frame).toHaveAttribute("src", /^https:\/\/www\.youtube-nocookie\.com\/embed\/xxxxxxxxxxx\?/);
  await expect(frame).toHaveAttribute("title", "الحديث الثالث: بني الإسلام على خمس");
  expect(asked.every((url) => url.startsWith("https://www.youtube-nocookie.com/"))).toBe(true);
});

test("one thing plays at a time", async ({ page }) => {
  await page.route(/youtube/, (route) => route.fulfill({ contentType: "text/html", body: "<title>player</title>" }));
  await openAudio(page);
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => position(page)).toBeGreaterThan(0);

  await page.getByRole("tab", { name: "فيديو" }).click();
  await page.getByRole("button", { name: "شغّل الفيديو" }).click();
  await expect(page.locator("iframe")).toHaveCount(1);
  expect(await paused(page), "the sound goes on beside the video").toBe(true);

  await page.getByRole("tab", { name: "صوت فقط" }).click();
  await expect(page.locator("iframe"), "the video goes on behind the sound").toHaveCount(0);
  await page.getByRole("tab", { name: "فيديو" }).click();
  await expect(page.locator("iframe"), "the video starts again by itself").toHaveCount(0);
});

test("15 seconds back and forward, and the keyboard for the place and the speed", async ({ page }) => {
  await openAudio(page);
  const forward = page.getByRole("button", { name: "تقديم 15 ثانية" });
  const back = page.getByRole("button", { name: "رجوع 15 ثانية" });
  const bar = page.getByRole("slider", { name: "مكان التشغيل" });
  // The player holds the lesson from the first press on.
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await page.getByRole("button", { name: "إيقاف مؤقت" }).click();
  await bar.fill("0");
  await forward.click();
  await forward.click();
  expect(await position(page)).toBeCloseTo(30, 0);
  await back.click();
  expect(await position(page)).toBeCloseTo(15, 0);
  await back.click();
  await back.click();
  expect(await position(page), "never before the start").toBe(0);

  await expect(bar).toHaveAttribute("aria-valuetext", "0:00 من 42:15");
  await bar.focus();
  // The bar runs from right to left, so left goes on.
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("ArrowLeft");
  await expect.poll(() => position(page)).toBe(2);
  await page.keyboard.press("ArrowRight");
  await expect(bar).toHaveAttribute("aria-valuetext", "0:01 من 42:15");
  await page.keyboard.press("End");
  await expect(bar).toHaveAttribute("aria-valuetext", "42:15 من 42:15");

  for (const speed of [1, 1.25, 1.5, 1.75, 2, 0.75, 1]) {
    const button = page.getByRole("button", { name: `السرعة ${speed}×`, exact: true });
    await expect(button).toBeVisible();
    expect(await sound(page).evaluate((audio: HTMLAudioElement) => audio.playbackRate)).toBe(speed);
    await button.press("Enter");
  }
});

test("the MP3 is saved under a readable name", async ({ page, request }) => {
  await page.goto(lesson);
  const link = page.getByRole("link", { name: "تحميل MP3" });
  const answer = await request.head((await link.getAttribute("href"))!);
  const name = encodeURIComponent("الأربعين النووية 03.mp3");
  expect(answer.headers()["content-disposition"]).toBe(`attachment; filename="lesson.mp3"; filename*=UTF-8''${name}`);
  const [download] = await Promise.all([page.waitForEvent("download"), link.click()]);
  expect(download.suggestedFilename()).toBe("الأربعين النووية 03.mp3");
});

test("the lessons lead to one another, and the ends lead nowhere", async ({ page }) => {
  await page.goto(lesson);
  await page.getByRole("link", { name: /الدرس التالي/ }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("الحديث الرابع: إن أحدكم يجمع خلقه");
  await page.getByRole("link", { name: /الدرس السابق/ }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("الحديث الثالث: بني الإسلام على خمس");

  await page.goto(`/series/${NAWAWI.slug}/1`);
  await expect(page.getByRole("link", { name: /الدرس السابق/ })).toHaveCount(0);
  // Lessons 25 to 27 of this series are a draft, a hidden and a deleted one.
  await page.goto(`/series/${TAWHID.slug}/24`);
  await expect(page.getByRole("link", { name: /الدرس التالي/ })).toHaveCount(0);
});

test("the filters, the order and the back button live in the address", async ({ page }) => {
  await page.goto("/series");
  const cards = page.getByRole("main").getByRole("heading", { level: 2 });
  await expect(cards).toHaveCount(5);
  await page.getByRole("link", { name: "حديث", exact: true }).click();
  await expect(page).toHaveURL(/category=/);
  await expect(page.getByRole("link", { name: "حديث", exact: true })).toHaveAttribute("aria-current", "true");
  await expect(cards.filter({ hasText: NAWAWI.title })).toHaveCount(1);
  await page.getByRole("link", { name: "جارية", exact: true }).click();
  await expect(page).toHaveURL(/category=.*status=ongoing/);
  await page.goBack();
  await expect(page).not.toHaveURL(/status/);
  await page.reload();
  await expect(page.getByRole("link", { name: "حديث", exact: true })).toHaveAttribute("aria-current", "true");

  await page.goto(`/series/${NAWAWI.slug}`);
  const rows = page.getByRole("main").getByRole("listitem");
  await expect(rows).toHaveCount(NAWAWI.lessons);
  await expect(rows.first()).toContainText("الحديث الأول");
  await page.getByRole("link", { name: "الأحدث أولًا" }).click();
  await expect(rows.first()).toContainText("الحديث 42");
});
