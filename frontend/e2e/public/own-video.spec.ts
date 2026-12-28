import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { lessonHref } from "../../src/lib/public-links";
import { makeFilm } from "../films";
import { signedInAdmin } from "./admin-api";
import { newSeries, putFilm } from "./film-lessons";
import { expect, test } from "./test";

/**
 * US3 and US4 of spec 005 — a visitor watches a film of ours, goes on where they left it, and goes on to «صوت فقط»
 * (FR-025 to FR-032, SC-005). The films are drawn by ffmpeg, sent like an admin's and prepared by the run's own worker.
 */
test.use({ viewport: { width: 390, height: 844 } });

const SECONDS = 60;
const TITLES = ["درس تجريبي بالفيديو", "درس تجريبي واقف من غير صوت", "درس تجريبي بيبدأ صوته متأخر"];
let admin: Awaited<ReturnType<typeof signedInAdmin>>;
let series: Awaited<ReturnType<typeof newSeries>>;
let film: { path: string; id: string };
let upright: { path: string; id: string };

test.beforeAll(async ({}, testInfo) => {
  test.setTimeout(400_000);
  admin = await signedInAdmin();
  series = await newSeries(admin, "سلسلة تجريبية بفيديوهات الموقع", TITLES.slice(0, 2));
  await putFilm(admin, series.items[0], makeFilm(testInfo.outputPath("درس تجريبي 1.mp4"), { seconds: SECONDS, size: "1280x720" }));
  await putFilm(admin, series.items[1], makeFilm(testInfo.outputPath("درس تجريبي 2.mp4"), { seconds: 5, size: "720x1280", sound: false }));
  await series.publish();
  film = { path: lessonHref(series.slug, 1), id: series.items[0] };
  upright = { path: lessonHref(series.slug, 2), id: series.items[1] };
});

test.afterAll(async () => {
  await series.remove();
  await admin.close();
});

const video = (page: Page) => page.getByTestId("video-panel").locator("video");
const position = (page: Page) => video(page).evaluate((element: HTMLVideoElement) => element.currentTime);
const heard = (page: Page) => page.getByTestId("audio").evaluate((element: HTMLAudioElement) => element.currentTime);
const lines = (page: Page) => video(page).evaluate((element: HTMLVideoElement) => element.videoHeight);
const button = (page: Page, name: string) => page.getByTestId("video-panel").getByRole("button", { name, exact: true });
const bar = (page: Page) => page.getByTestId("video-panel").getByRole("slider", { name: "مكان التشغيل" });
const press = (page: Page) => page.getByRole("button", { name: "شغّل الفيديو" }).click();

async function watch(page: Page, path = film.path): Promise<void> {
  await page.goto(path);
  await press(page);
  await expect(button(page, "إيقاف مؤقت")).toBeVisible();
  await expect.poll(() => position(page)).toBeGreaterThan(0.3);
}

async function expectAccessible(page: Page, label: string): Promise<void> {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), label).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
}

test("nothing of a film and nothing that plays it is asked for before the press", async ({ page }) => {
  const asked: string[] = [];
  const counted: (string | null)[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/v1/plays") counted.push(request.postData());
  });
  const scripts: Promise<string>[] = [];
  page.on("request", (request) => asked.push(request.url()));
  page.on("response", (response) => {
    if (response.request().resourceType() === "script") scripts.push(response.text());
  });
  const playsFilms = async () => (await Promise.all(scripts)).filter((text) => text.includes("hlsManifestParsed")).length;
  const ofFilms = () => asked.filter((url) => /\/hls\/|\.m3u8|\.m4s|\.mp4/.test(url));

  await page.goto(film.path, { waitUntil: "networkidle" });
  await expect(page.getByTestId("video-panel")).toContainText("مشغّل الموقع");
  await expect(page.getByTestId("video-panel")).toContainText("1:00");
  await expect(page.getByRole("link", { name: "افتح على يوتيوب" })).toHaveCount(0);
  expect(ofFilms()).toEqual([]);
  expect(counted).toEqual([]);
  expect(await playsFilms()).toBe(0);

  await press(page);
  await expect.poll(() => position(page)).toBeGreaterThan(0.3);
  expect(await playsFilms()).toBe(1);
  // One more play of the lesson, once (spec 006, FR-042).
  expect(counted).toEqual([JSON.stringify({ item_id: film.id })]);
  expect(ofFilms()[0]).toMatch(/\/media\/[0-9a-f-]{36}\/hls\/[0-9a-f]{24}\/master\.m3u8$/);
  // Nobody else is asked, and the film stays in the page.
  expect(new Set(asked.map((url) => new URL(url).hostname))).toEqual(new Set(["127.0.0.1"]));
  await expect(video(page)).toHaveAttribute("playsinline", "");
});

test("play, the bar, 15 seconds, the speed and the picture itself", async ({ page }) => {
  await watch(page);
  await button(page, "تقديم 15 ثانية").click();
  await expect.poll(() => position(page)).toBeGreaterThan(15);
  await button(page, "رجوع 15 ثانية").click();
  await expect.poll(() => position(page)).toBeLessThan(10);
  await bar(page).fill("30");
  await expect.poll(() => position(page)).toBeGreaterThan(30);

  await button(page, "السرعة 1×").click();
  expect(await video(page).evaluate((element: HTMLVideoElement) => element.playbackRate)).toBe(1.25);

  await video(page).click();
  await expect(button(page, "تشغيل")).toBeVisible();
  const stopped = await position(page);
  await page.waitForTimeout(400);
  expect(await position(page)).toBe(stopped);
  await video(page).click();
  await expect.poll(() => position(page)).toBeGreaterThan(stopped);
});

test("the quality is chosen from a list, by touch and by keyboard, and stays on the device", async ({ page }) => {
  await watch(page);
  const menu = page.getByRole("menu", { name: "الجودة" });
  await button(page, "الجودة: تلقائي").click();
  await expect(menu.getByRole("menuitemradio")).toHaveText(["تلقائي", "عالية · 720", "أقل · 480 · بيوفّر نت"]);
  await expect(menu.getByRole("menuitemradio", { name: "تلقائي" })).toBeFocused();
  await expectAccessible(page, "the list of the quality");

  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("Enter");
  await expect(menu).toHaveCount(0);
  await expect(button(page, "الجودة: 480")).toBeFocused();
  const before = await position(page);
  await expect.poll(() => lines(page), { timeout: 20_000 }).toBe(480);
  expect(await position(page), "it goes on, and does not start over").toBeGreaterThanOrEqual(before);

  await page.setViewportSize({ width: 1440, height: 900 });
  await button(page, "الجودة: 480").click();
  const [opener, list] = [await button(page, "الجودة: 480").boundingBox(), await menu.boundingBox()];
  expect(list!.y, "the list is under the buttons").toBeGreaterThanOrEqual(opener!.y + opener!.height);
  await menu.getByRole("menuitemradio", { name: "عالية · 720" }).click();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect.poll(() => lines(page), { timeout: 20_000 }).toBe(720);
  await button(page, "الجودة: 720").click();
  await page.keyboard.press("Escape");
  await expect(menu).toHaveCount(0);
  await expect(button(page, "الجودة: 720")).toBeFocused();

  await page.reload();
  await press(page);
  await expect(button(page, "الجودة: 720")).toBeVisible();
  await expect.poll(() => lines(page)).toBe(720);
});

test("the keyboard: space, the arrows and the full screen, whatever language it writes", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await watch(page);
  await expect(button(page, "إيقاف مؤقت"), "the next press is under the finger").toBeFocused();
  await page.keyboard.press("Space");
  await expect(button(page, "تشغيل")).toBeVisible();

  // The bar grows to the left, and so do the arrows.
  const stopped = await position(page);
  await page.keyboard.press("ArrowLeft");
  await expect.poll(() => position(page)).toBeCloseTo(stopped + 15, 0);
  await page.keyboard.press("ArrowRight");
  await expect.poll(() => position(page)).toBeCloseTo(stopped, 0);

  const full = () => page.evaluate(() => document.fullscreenElement?.tagName ?? null);
  await page.keyboard.press("KeyF");
  await expect.poll(full).toBe("VIDEO");
  await expect(video(page)).toHaveAttribute("controls", "");
  await page.evaluate(() => document.exitFullscreen());
  await expect.poll(full).toBe(null);
  await expect(video(page)).not.toHaveAttribute("controls");
  await button(page, "ملء الشاشة").click();
  await expect.poll(full).toBe("VIDEO");
});

test("a visitor who left goes on from there, and can start over", async ({ page }) => {
  await watch(page);
  await bar(page).fill("25");
  await expect.poll(() => position(page)).toBeGreaterThan(25.5);
  await button(page, "إيقاف مؤقت").click();
  await page.goto(`/series/${series.slug}`);
  await expect(page.getByRole("link", { name: /أكمل/ })).toBeVisible();

  await page.goto(film.path);
  await expect(page.getByRole("tab", { name: "فيديو" })).toHaveAttribute("aria-selected", "true");
  await press(page);
  await expect(page.getByTestId("resume")).toContainText(/هنكمّل من 0:2[56]/);
  await expect.poll(() => position(page)).toBeGreaterThan(25.5);
  await page.getByRole("button", { name: "من الأول" }).click();
  await expect.poll(() => position(page)).toBeLessThan(5);
  await expect(page.getByTestId("resume")).toHaveCount(0);
  await expect(button(page, "إيقاف مؤقت")).toBeFocused();
});

test("a pause while the film is on its way to its place does not lose the place", async ({ page }) => {
  await watch(page);
  await bar(page).fill("25");
  await expect.poll(() => position(page)).toBeGreaterThan(25.5);
  await button(page, "إيقاف مؤقت").click();
  await page.goto(`/series/${series.slug}`);

  // Chrome says that a film which is paused in this moment stands at 0, although it goes on from its place.
  await page.addInitScript(() => {
    const pause = () => document.querySelector<HTMLElement>('[data-testid="video-panel"] button[aria-label="إيقاف مؤقت"]')?.click();
    document.addEventListener("seeking", () => setTimeout(pause), { capture: true, once: true });
  });
  await page.goto(film.path);
  await press(page);
  await expect(button(page, "تشغيل")).toBeVisible();
  await expect.poll(() => video(page).evaluate((element: HTMLVideoElement) => element.readyState)).toBe(4);
  await page.waitForTimeout(500);
  await expect(bar(page)).toHaveValue(/^2[56]$/);
  await button(page, "تشغيل").click();
  await expect.poll(() => position(page)).toBeGreaterThan(25.5);
  await expect(bar(page)).toHaveValue(/^2[56]$/);

  await page.goto(`/series/${series.slug}`);
  await page.goto(film.path);
  await press(page);
  await expect(page.getByTestId("resume")).toContainText(/هنكمّل من 0:2[56]/);
});

test("a film that was watched is marked, and the next lesson is offered and does not start", async ({ page }) => {
  await watch(page);
  await bar(page).fill("58");
  const next = page.getByTestId("next-lesson");
  await expect(next).toContainText(TITLES[1], { timeout: 20_000 });
  await page.waitForTimeout(700);
  expect(decodeURI(page.url())).toContain(decodeURI(film.path));
  await next.getByRole("button", { name: "افتح الدرس التالي" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(TITLES[1]);
  await page.goto(`/series/${series.slug}`);
  await expect(page.getByRole("main").getByRole("listitem").filter({ hasText: TITLES[0] })).toContainText("سمعته");
});

test("one thing plays at a time: the sound of another page, the film, and another tab", async ({ page, context }) => {
  await page.goto(film.path);
  await page.getByRole("tab", { name: "صوت فقط" }).click();
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => heard(page)).toBeGreaterThan(0.3);
  const quiet = (tab: Page) => tab.getByTestId("audio").evaluate((element: HTMLAudioElement) => element.paused);
  const still = (tab: Page) => video(tab).evaluate((element: HTMLVideoElement) => element.paused);

  await page.getByRole("tab", { name: "فيديو" }).click();
  await press(page);
  await expect.poll(() => still(page)).toBe(false);
  expect(await quiet(page)).toBe(true);

  const other = await context.newPage();
  await watch(other);
  await expect.poll(() => still(page)).toBe(true);
  await page.bringToFront();
  await button(page, "تشغيل").click();
  await expect.poll(() => still(other)).toBe(true);
});

test("«صوت فقط» goes on where the film was, and the small player keeps it over a reload", async ({ page }) => {
  await page.goto(film.path);
  await page.getByRole("tab", { name: "صوت فقط" }).click();
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await page.getByRole("slider", { name: "مكان التشغيل" }).fill("5");
  await expect.poll(() => heard(page)).toBeGreaterThan(5.2);

  await page.getByRole("tab", { name: "فيديو" }).click();
  await press(page);
  await bar(page).fill("30");
  await expect.poll(() => position(page)).toBeGreaterThan(30.5);
  await page.getByRole("tab", { name: "صوت فقط" }).click();
  await expect.poll(() => heard(page), "it plays, because the film played").toBeGreaterThan(30.6);
  expect(await heard(page)).toBeLessThan(33);
  await expect(page.getByRole("button", { name: "إيقاف مؤقت" })).toBeVisible();

  // And back again, by the same clock, also so near to the end that the memory would begin the lesson again.
  await page.getByRole("tab", { name: "فيديو" }).click();
  await press(page);
  await expect.poll(() => position(page)).toBeGreaterThan(30.6);
  expect(await position(page)).toBeLessThan(36);
  await bar(page).fill("22");
  await expect.poll(() => position(page)).toBeGreaterThan(22.2);
  await button(page, "إيقاف مؤقت").click();

  // The small player on another page holds the lesson at the place of the film, also after a reload. The last half
  // minute of a lesson is no place that is offered again.
  await page.getByRole("link", { name: "رجوع للسلسلة" }).click();
  const mini = page.getByTestId("player-slot");
  await expect(mini).toContainText(TITLES[0]);
  await page.reload();
  await mini.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => heard(page)).toBeGreaterThan(22.1);
  expect(await heard(page)).toBeLessThan(26);
});

test("the sound of a film is a file with the lesson's name", async ({ page }) => {
  await page.goto(film.path);
  const link = page.getByRole("link", { name: "تحميل MP3" });
  await expect(link).toBeVisible();
  const answer = await page.request.get((await link.getAttribute("href")) ?? "");
  expect(answer.headers()["content-type"]).toBe("audio/mpeg");
  expect(decodeURIComponent(answer.headers()["content-disposition"])).toContain(TITLES[0]);
});

test("a storage that stops answering says so, and a retry goes on from the same place", async ({ page }) => {
  test.setTimeout(120_000);
  // The end of the film is not there. hls.js asks for it for half a minute before it gives up.
  await page.route(/\/s0000[5-9]\.ts$/, (route) => route.abort());
  await watch(page);
  await bar(page).fill("50");
  const alert = page.getByTestId("video-panel").getByRole("alert");
  await expect(alert).toContainText("الفيديو مش راضي يشتغل. اتأكد من النت.", { timeout: 60_000 });
  await expect(page.getByTestId("video-position")).toHaveText("0:50");
  await expectAccessible(page, "a film that does not play");
  await page.unroute(/\/s0000[5-9]\.ts$/);
  await alert.getByRole("button", { name: "حاول تاني" }).click();
  await expect.poll(() => position(page)).toBeGreaterThan(50);
  await expect(alert).toBeEmpty();
});

test("an upright film without a sound: black at its sides, and nobody offers to listen", async ({ page }) => {
  await watch(page, upright.path);
  const size = await video(page).evaluate((element: HTMLVideoElement) => [element.videoWidth < element.videoHeight, element.clientWidth / element.clientHeight]);
  expect(size[0]).toBe(true);
  expect(size[1]).toBeCloseTo(16 / 9, 1);
  await expect(page.getByRole("tab")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "تحميل MP3" })).toHaveCount(0);
  await expect(page.getByTestId("video-panel")).not.toContainText("صوت فقط");
});

test("a browser that cannot play a film says so", async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(window, "MediaSource", { value: undefined });
    Object.defineProperty(window, "ManagedMediaSource", { value: undefined });
    HTMLVideoElement.prototype.canPlayType = () => "";
  });
  await page.goto(film.path);
  await press(page);
  await expect(page.getByTestId("video-panel")).toHaveText("المتصفح ده مش بيشغّل الفيديو. تقدر تسمع الدرس من «صوت فقط».");
  await page.goto(upright.path);
  await press(page);
  await expect(page.getByTestId("video-panel")).toHaveText("المتصفح ده مش بيشغّل الفيديو.");
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`axe before the press and while the film plays, ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    for (const viewport of [{ width: 390, height: 844 }, { width: 1440, height: 900 }]) {
      await page.setViewportSize(viewport);
      await page.goto(film.path);
      await expectAccessible(page, `${viewport.width}, before`);
      await press(page);
      await expect.poll(() => position(page)).toBeGreaterThan(0.2);
      await expectAccessible(page, `${viewport.width}, playing`);
    }
  });
}

test.describe("without JavaScript", () => {
  test.use({ javaScriptEnabled: false });

  test("a lesson offers its sound, and one without a sound says what a film needs", async ({ page }) => {
    await page.goto(film.path);
    await expect(page.locator("audio[controls]")).toBeVisible();
    await expect(page.getByRole("button", { name: "شغّل الفيديو" })).toBeHidden();
    await page.goto(upright.path);
    await expect(page.locator("noscript p")).toHaveText("الفيديو محتاج جافاسكريبت شغّال في المتصفح.");
    await expect(page.locator("noscript p")).toBeVisible();
    await expect(page.getByRole("button", { name: "شغّل الفيديو" })).toBeHidden();
  });
});

test.describe("on a slow line", () => {
  async function hold(page: Page, megabits: number): Promise<void> {
    const network = await page.context().newCDPSession(page);
    await network.send("Network.enable");
    await network.send("Network.emulateNetworkConditions", { offline: false, latency: 60, downloadThroughput: (megabits * 1_000_000) / 8, uploadThroughput: -1 });
  }

  test("5 Mbit/s: it starts within 3 seconds after the press", async ({ page }) => {
    await page.goto(film.path, { waitUntil: "networkidle" });
    await hold(page, 5);
    const pressed = Date.now();
    await press(page);
    await expect.poll(() => position(page), { intervals: [50], timeout: 10_000 }).toBeGreaterThan(0);
    expect(Date.now() - pressed).toBeLessThan(3_000);
  });

  test("1 Mbit/s: «أقل» plays the whole film without waiting", async ({ page }) => {
    test.setTimeout(150_000);
    await page.addInitScript(() => localStorage.setItem("alshimy.quality.v1", "480"));
    await page.goto(film.path, { waitUntil: "networkidle" });
    await hold(page, 1);
    await press(page);
    await expect.poll(() => position(page), { timeout: 20_000 }).toBeGreaterThan(0.5);
    await video(page).evaluate((element) => {
      const seen = window as unknown as { waits: number };
      seen.waits = 0;
      element.addEventListener("waiting", () => (seen.waits += 1));
    });
    await expect(page.getByTestId("next-lesson")).toBeVisible({ timeout: (SECONDS + 20) * 1000 });
    expect(await page.evaluate(() => (window as unknown as { waits: number }).waits)).toBe(0);
    expect(await lines(page)).toBe(480);
  });
});
