import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { CHANNEL, youTube } from "../youtube";
import { signedInAdmin } from "./admin-api";
import { NAWAWI, TAWHID } from "./pages";
import { expect, test } from "./test";

/**
 * US3 of spec 004 — the front page shows the live lesson, and changes back (FR-023 to FR-028; quickstart A3).
 * YouTube is the run's own fake, which the run's worker asks every five seconds. The player's address is answered
 * here: no test talks to the real one.
 */

const PHONE = { width: 390, height: 844 };
const DESKTOP = { width: 1440, height: 900 };
const BADGE = "الشيخ الشيمي مباشر الآن";

let link: string | null = null;

test.beforeAll(async () => {
  await youTube({ do: "clear" });
  const admin = await signedInAdmin();
  link = await admin.setYouTube(CHANNEL);
  await admin.close();
});

test.afterAll(async () => {
  await youTube({ do: "reset" });
  const admin = await signedInAdmin();
  await admin.setYouTube(link);
  await admin.close();
});

test.beforeEach(async ({ context }) => {
  // Each test has a stream of its own, so the one before it has to be off the site.
  await youTube({ do: "clear" });
  await context.route(/^https:\/\/([a-z0-9-]+\.)*(youtube|youtube-nocookie|facebook)\.com\//, (route) =>
    route.fulfill({ contentType: "text/html", body: "<!doctype html><title>player</title><p>player</p>" }),
  );
});

const start = (video: string, title: string, more: object = {}) => youTube({ do: "start_live", video, title, viewers: 312, ...more });

/** Waits until the worker has seen what the fake says. */
async function seen(page: Page, video: string | null): Promise<void> {
  await expect
    .poll(async () => (await (await page.request.get("/api/v1/live")).json()).live?.youtube_id ?? null, { timeout: 30_000 })
    .toBe(video);
}

/** An open page asks at once when it is looked at again; the test does not wait for its 30 seconds. */
const lookAgain = (page: Page) => page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));

const hero = (page: Page) => page.getByTestId("hero");
const title = (page: Page) => page.getByRole("heading", { level: 1 });
const frame = (page: Page) => hero(page).locator("iframe");

test("an open page and a new one show the stream, and go back when it ends", async ({ page, context }) => {
  test.setTimeout(120_000);
  const foreign: string[] = [];
  context.on("request", (request) => {
    if (!/^(localhost|127\.0\.0\.1)$/.test(new URL(request.url()).hostname)) foreign.push(request.url());
  });
  await seen(page, null);
  await page.setViewportSize(PHONE);
  await page.goto("/");
  await expect(title(page)).toHaveText(TAWHID.title);
  await expect(page.getByTestId("live-badge")).toHaveCount(0);
  const news = page.getByRole("status").first();
  await expect(news).toHaveText("");
  // The visitor stands on the button of the old hero.
  await page.getByRole("link", { name: "ابدأ السلسلة" }).focus();

  await test.step("the open page changes without a reload, within its half minute", async () => {
    await start("testlive001", "درس تجريبي مباشر");
    await expect(title(page)).toHaveText("درس تجريبي مباشر", { timeout: 45_000 });
    await expect(page.getByTestId("live-badge")).toHaveText(BADGE);
    await expect(page.getByTestId("live-facts")).toHaveText("بدأ الآن");
    await expect(hero(page)).toContainText("بث مباشر على يوتيوب");
    await expect(hero(page)).toContainText("312 يشاهد الآن");
    await expect(news).toHaveText(BADGE);
    // What had the focus is gone, so the new title has it.
    await expect(title(page)).toBeFocused();
    await expect(page.getByRole("heading", { level: 2 }).first()).toHaveText("السلاسل الجارية");
  });

  await test.step("a page opened now has it from the server", async () => {
    // The scripts hold what the page goes back to; the page itself does not show it.
    const answer = (await (await page.request.get("/")).text()).replace(/<script[^>]*>.*?<\/script>/gs, "");
    expect(answer).toContain("درس تجريبي مباشر");
    expect(answer).not.toContain("ابدأ السلسلة");
  });

  await test.step("only numbers change: nothing is said, and the hero stays", async () => {
    await youTube({ do: "set", video: "testlive001", viewers: 1280 });
    await expect(async () => {
      await lookAgain(page);
      await expect(hero(page)).toContainText("1,280 يشاهد الآن", { timeout: 1_000 });
    }).toPass({ timeout: 30_000 });
    await expect(news).toHaveText(BADGE);
  });

  await test.step("it ends", async () => {
    await youTube({ do: "end_live", video: "testlive001" });
    await seen(page, null);
    await lookAgain(page);
    await expect(title(page)).toHaveText(TAWHID.title);
    await expect(news).toHaveText("انتهى البث المباشر");
  });
  expect(foreign, "requests to other hosts, though nobody pressed play").toEqual([]);
});

test("someone who reads further down keeps their place", async ({ page }) => {
  test.setTimeout(90_000);
  await seen(page, null);
  await page.setViewportSize(PHONE);
  await page.goto("/");
  const heading = page.getByRole("heading", { name: "تصفّح حسب العلم" });
  await heading.evaluate((element) => element.scrollIntoView({ block: "center", behavior: "instant" }));
  const place = async () => (await heading.boundingBox())!.y;
  const before = await place();
  await start("testlive002", "درس تجريبي مباشر");
  await seen(page, "testlive002");
  await lookAgain(page);
  await expect(title(page)).toHaveText("درس تجريبي مباشر");
  expect(Math.abs((await place()) - before)).toBeLessThanOrEqual(1);
});

test("one thing plays at a time, and a stream that is watched is not taken away", async ({ page }) => {
  test.setTimeout(120_000);
  await start("testlive003", "درس تجريبي مباشر");
  await page.setViewportSize(PHONE);
  await page.goto(`/series/${NAWAWI.slug}/5`);
  await seen(page, "testlive003");
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect(page.getByRole("button", { name: "إيقاف مؤقت" })).toBeVisible();
  await page.getByRole("link", { name: "رجوع للسلسلة" }).click();
  await page.getByTestId("bottom-nav").getByRole("link", { name: "الرئيسية" }).click();
  await expect(title(page)).toHaveText("درس تجريبي مباشر");

  const playing = () => page.getByTestId("audio").evaluate((audio: HTMLAudioElement) => !audio.paused);
  expect(await playing()).toBe(true);
  await page.getByRole("button", { name: "شاهد البث المباشر" }).click();
  await expect(frame(page)).toHaveAttribute("src", /^https:\/\/www\.youtube-nocookie\.com\/embed\/testlive003\?autoplay=1/);
  expect(await playing()).toBe(false);
  await expect(page.getByTestId("live-facts")).toContainText("312 يشاهد الآن");

  await test.step("it ends while the visitor watches", async () => {
    // A mark on the element: the same frame has to be there afterwards, not a new one.
    await frame(page).evaluate((element) => element.setAttribute("data-mark", "same"));
    await youTube({ do: "end_live", video: "testlive003" });
    await seen(page, null);
    await lookAgain(page);
    await expect(page.getByTestId("live-badge")).toHaveCount(0);
    await expect(frame(page)).toHaveAttribute("data-mark", "same");
    await expect(title(page)).toHaveText("درس تجريبي مباشر");
  });

  await test.step("another stream does not push it out, and a lesson does", async () => {
    await start("testlive004", "درس تجريبي تاني مباشر");
    await seen(page, "testlive004");
    await lookAgain(page);
    await expect(frame(page)).toHaveAttribute("data-mark", "same");
    await page.getByTestId("player-slot").getByRole("button", { name: "تشغيل", exact: true }).click();
    await expect(frame(page)).toHaveCount(0);
    await expect(title(page)).toHaveText("درس تجريبي تاني مباشر");
  });
});

test("a stream that may not be embedded has a button to YouTube", async ({ page }) => {
  await start("testlive005", "درس تجريبي مباشر", { embeddable: false });
  await seen(page, "testlive005");
  await page.goto("/");
  await expect(title(page)).toHaveText("درس تجريبي مباشر");
  await expect(hero(page).getByRole("button")).toHaveCount(0);
  await expect(hero(page).getByRole("link", { name: "شاهد على يوتيوب" })).toHaveAttribute("href", "https://www.youtube.com/watch?v=testlive005");
  await expect(hero(page)).toContainText(`${BADGE} على يوتيوب`);
});

test("the desktop has its buttons, and no violation in both themes", async ({ page }) => {
  test.setTimeout(90_000);
  await start("testlive006", "درس تجريبي مباشر");
  await seen(page, "testlive006");
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    for (const viewport of [PHONE, DESKTOP]) {
      await page.setViewportSize(viewport);
      await page.goto("/");
      await expect(page.getByTestId("live-badge")).toBeVisible();
      const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
      expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${colorScheme} ${viewport.width}`).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    }
  }
  await expect(hero(page).getByRole("link", { name: "جدول الدروس" })).toHaveAttribute("href", "/schedule");
  await page.getByRole("button", { name: "شاهد على الموقع" }).click();
  await expect(frame(page)).toBeFocused();
});

test.describe("without JavaScript", () => {
  test.use({ javaScriptEnabled: false });
  test("the stream has its title and a link", async ({ page }) => {
    await start("testlive007", "درس تجريبي مباشر");
    await seen(page, "testlive007");
    await page.goto("/");
    await expect(title(page)).toHaveText("درس تجريبي مباشر");
    await expect(page.getByTestId("live-badge")).toHaveText(BADGE);
    await expect(page.getByTestId("live-panel")).toBeHidden();
    await expect(hero(page).getByRole("link", { name: "افتح على يوتيوب" })).toHaveAttribute("href", "https://www.youtube.com/watch?v=testlive007");
  });
});
