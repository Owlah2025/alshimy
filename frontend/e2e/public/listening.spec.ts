import type { Browser, BrowserContext, Page } from "@playwright/test";
import { lessonHref } from "../../src/lib/public-links";
import { strings } from "../../src/lib/strings";
import { signIn } from "../accounts";
import { makeFilm } from "../films";
import { LISTENER, LOCKED_STUDENT, SHORT_STUDENT, STUDENT, type SeededPrincipal } from "../session/principals";
import { signInWithSeededSession } from "../session/sign-in";
import { signedInAdmin } from "./admin-api";
import { newSeries, putFilm, storeFile } from "./film-lessons";
import { LISTENED, lessonID, NAWAWI, TAWHID } from "./pages";
import { expect, test } from "./test";

/**
 * US4 of 007 — listening goes along with the account (FR-013 to FR-015, SC-007; research R7). Every browser context is a
 * device. The seeded sounds are silent files of the drawn lengths.
 */

/** The throwaway password of every seeded account. */
const SEEDED_PASSWORD = "StudentPassword123!";
const OLD_BOX = "alshimy.listening.v1";
const ACCOUNT_BOX = "alshimy.listening.account.v1";
const PLAYER = "alshimy.player.v1";
const words = strings.public.player;

/** Lessons with a sound alone, so their player is there at once. */
const fifth = { path: `/series/${NAWAWI.slug}/5`, id: lessonID(2, 5), title: "الحديث الخامس: من أحدث في أمرنا هذا" };

type Kept = Record<string, { p: number; done: boolean; v?: number; u?: unknown }>;
const box = (page: Page, key: string) => page.evaluate((name) => JSON.parse(localStorage.getItem(name) ?? "null") as Kept | null, key);
const keys = (page: Page) => page.evaluate(() => Object.keys(localStorage).sort());
/** What a device still has to send. */
const unsent = async (page: Page) => Object.values((await box(page, ACCOUNT_BOX)) ?? { nothing: { u: "not there" } }).filter(({ u }) => u).length;

const position = (page: Page) => page.getByTestId("audio").evaluate((audio: HTMLAudioElement) => audio.currentTime);
const playing = (page: Page) => page.getByTestId("audio").evaluate((audio: HTMLAudioElement) => !audio.paused);
/** On the page of a lesson: the small player can hold another one, with the same buttons. */
const panel = (page: Page) => page.getByTestId("audio-panel");
const play = (page: Page) => panel(page).getByRole("button", { name: words.play, exact: true });
const pause = (page: Page) => panel(page).getByRole("button", { name: words.pause });
const seek = (page: Page, seconds: number) => panel(page).getByRole("slider", { name: words.position }).fill(String(seconds));

async function device(browser: Browser, width = 390): Promise<BrowserContext> {
  return browser.newContext({ viewport: { width, height: width === 390 ? 844 : 900 } });
}

/** Signs a device in. Its first page of the account gives it the mark, as after the sign-in page. */
async function signedIn(browser: Browser, who: SeededPrincipal, context?: BrowserContext): Promise<Page> {
  const page = await signInWithSeededSession(context ?? (await device(browser)), who);
  await page.goto("/me");
  await expect(page.getByTestId("account-name")).toBeVisible();
  await expect.poll(() => unsent(page)).toBe(0);
  return page;
}

/** Hears a lesson from a place, for a moment, and pauses. Answers with the place, once the account has it. */
async function hear(page: Page, path: string, from: number): Promise<number> {
  await page.goto(path);
  await play(page).click();
  await expect(pause(page)).toBeVisible();
  await seek(page, from);
  await expect.poll(() => position(page)).toBeGreaterThan(from + 0.2);
  await pause(page).click();
  await expect.poll(() => unsent(page), { timeout: 10_000 }).toBe(0);
  return Math.floor(await position(page));
}

const clock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;

test("a lesson that is paused on the phone goes on on the laptop, and back, whatever their clocks say", async ({ browser }) => {
  const pocket = await device(browser);
  // The phone is a day ahead.
  await pocket.addInitScript(() => {
    const real = Date.now;
    Date.now = () => real() + 86_400_000;
  });
  const phone = await signedIn(browser, STUDENT, pocket);
  const laptop = await signedIn(browser, STUDENT, await device(browser, 1440));

  const first = await hear(phone, fifth.path, 600);
  await laptop.goto(fifth.path);
  await expect(laptop.getByText(words.resume(clock(first)))).toBeVisible();
  const second = await hear(laptop, fifth.path, 1200);
  expect(second).toBeGreaterThanOrEqual(1200);

  // The small player of the phone still holds the lesson: it moves to where the laptop stopped, and writes nothing over it.
  await phone.goto("/");
  await expect(phone.getByTestId("player-slot")).toContainText(clock(second));
  await phone.getByTestId("player-slot").getByRole("button", { name: words.play }).click();
  await expect.poll(() => position(phone)).toBeGreaterThan(second);
  expect(await position(phone)).toBeLessThan(second + 10);
  await phone.context().close();
  await laptop.context().close();
});

test("what a device heard before the account comes along, and is there again after signing out", async ({ browser }) => {
  const laptop = await device(browser);
  const before = await laptop.newPage();
  await before.goto("/privacy");
  await before.evaluate((entries) => entries.forEach(([key, value]) => localStorage.setItem(key, value)), LISTENED);
  const old = await before.evaluate((key) => localStorage.getItem(key), OLD_BOX);
  await before.close();

  const page = await signedIn(browser, SHORT_STUDENT, laptop);
  // Also on this very page, which the server drew before the device had sent anything.
  await expect(page.getByTestId("begun-series")).toContainText(NAWAWI.title);
  const phone = await signedIn(browser, SHORT_STUDENT);
  await phone.goto(`/series/${NAWAWI.slug}`);
  await expect(phone.getByRole("main")).toContainText("2 من 42");
  await phone.goto(`/series/${NAWAWI.slug}/3`);
  await phone.getByRole("tab", { name: strings.public.lesson.audio }).click();
  await expect(phone.getByText(words.resume("12:40"))).toBeVisible();

  // Something heard with the account stays with the account.
  await hear(page, fifth.path, 300);
  expect(await page.evaluate((key) => localStorage.getItem(key), OLD_BOX)).toBe(old);
  await page.goto("/me");
  await page.getByRole("button", { name: strings.auth.session.signOut, exact: true }).click();
  await expect(page).toHaveURL(/\/auth\/login/);
  expect(await keys(page)).not.toContain(ACCOUNT_BOX);
  await page.goto(`/series/${NAWAWI.slug}`);
  await expect(page.getByRole("main")).toContainText("2 من 42");
  expect(await page.evaluate((key) => localStorage.getItem(key), OLD_BOX)).toBe(old);
  await laptop.close();
  await phone.context().close();
});

test("a series that another device began is counted on one that never opened it", async ({ browser }) => {
  const page = await signedIn(browser, LISTENER);
  await page.goto(`/series/${TAWHID.slug}`);
  await expect(page.getByRole("main")).toContainText("9 من 24");
  await expect(page.getByRole("link", { name: strings.public.series.goOn(10) })).toBeVisible();
  await page.context().close();
});

test("a lesson marked as heard before signing in leaves the place of the phone alone", async ({ browser }) => {
  const phone = await signedIn(browser, LOCKED_STUDENT);
  const place = await hear(phone, fifth.path, 1800);

  const laptop = await device(browser, 1440);
  const visitor = await laptop.newPage();
  await visitor.goto(fifth.path);
  await visitor.getByRole("button", { name: strings.public.lesson.markHeard }).click();
  expect((await box(visitor, OLD_BOX))![fifth.id]).toMatchObject({ p: 0, done: true });
  // Through the form this time, as a person does it.
  await signIn(visitor, LOCKED_STUDENT.email, SEEDED_PASSWORD);
  await expect(visitor).toHaveURL(/\/me$/, { timeout: 20_000 });
  await expect.poll(() => unsent(visitor)).toBe(0);

  await phone.reload();
  await expect(phone.getByRole("button", { name: strings.public.lesson.heard })).toBeVisible();
  await expect(phone.getByText(words.resume(clock(place)))).toBeVisible();
  await phone.context().close();
  await laptop.close();
});

test("a film and a sound file of its own each go on at their own place on a third device", async ({ browser }, testInfo) => {
  test.setTimeout(300_000);
  const admin = await signedInAdmin();
  const series = await newSeries(admin, "سلسلة تجريبية للسماع من أكتر من جهاز", ["درس تجريبي بفيديو وصوت"]);
  try {
    await putFilm(admin, series.items[0], makeFilm(testInfo.outputPath("درس تجريبي.mp4"), { seconds: 90, size: "640x360" }));
    const sound = await storeFile(admin, "AUDIO", "e2e/fixtures/silent-60s.mp3");
    await admin.change("PATCH", `/items/${series.items[0]}`, "", { audio_asset_id: sound });
    await series.publish();
    const path = lessonHref(series.slug, 1);

    const phone = await signedIn(browser, LOCKED_STUDENT);
    await phone.goto(path);
    await phone.getByRole("button", { name: words.playVideo }).click();
    const film = phone.getByTestId("video-panel");
    await expect(film.getByRole("button", { name: words.pause, exact: true })).toBeVisible();
    await film.getByRole("slider", { name: words.position }).fill("45");
    const watched = () => film.locator("video").evaluate((video: HTMLVideoElement) => video.currentTime);
    await expect.poll(watched).toBeGreaterThan(45.2);
    await film.getByRole("button", { name: words.pause, exact: true }).click();
    await expect.poll(() => unsent(phone), { timeout: 10_000 }).toBe(0);
    const seen = Math.floor(await watched());

    const laptop = await signedIn(browser, LOCKED_STUDENT, await device(browser, 1440));
    await laptop.goto(path);
    await laptop.getByRole("tab", { name: strings.public.lesson.audio }).click();
    await play(laptop).click();
    await expect(pause(laptop)).toBeVisible();
    await seek(laptop, 15);
    await expect.poll(() => position(laptop)).toBeGreaterThan(15.2);
    await pause(laptop).click();
    await expect.poll(() => unsent(laptop), { timeout: 10_000 }).toBe(0);
    const listened = Math.floor(await position(laptop));

    const third = await signedIn(browser, LOCKED_STUDENT);
    // The sound was used last, so the lesson opens on it.
    await third.goto(path);
    await expect(third.getByText(words.resume(clock(listened)))).toBeVisible();
    await third.getByRole("tab", { name: strings.public.lesson.video, exact: true }).click();
    await third.getByRole("button", { name: words.playVideo }).click();
    await expect(third.getByText(words.resume(clock(seen)))).toBeVisible();
    for (const page of [phone, laptop, third]) await page.context().close();
  } finally {
    await series.remove();
    await admin.close();
  }
});

test("signing out on a shared computer leaves nothing, also in a second tab where a lesson plays, for the next student either", async ({ browser }) => {
  const computer = await device(browser, 1440);
  const account = await signedIn(browser, STUDENT, computer);
  await account.evaluate(([key, value]) => localStorage.setItem(key, value), LISTENED[0]);
  const old = await account.evaluate((key) => localStorage.getItem(key), OLD_BOX);

  const player = await computer.newPage();
  await player.goto(`/series/${NAWAWI.slug}/8`);
  await play(player).click();
  await expect(pause(player)).toBeVisible();
  await seek(player, 900);
  await expect.poll(() => position(player)).toBeGreaterThan(900.5);
  await player.getByRole("link", { name: "رجوع للسلسلة" }).or(player.getByRole("link", { name: NAWAWI.title })).first().click();
  await expect(player.getByTestId("player-slot")).toBeVisible();
  expect(await keys(player)).toEqual(expect.arrayContaining([ACCOUNT_BOX, PLAYER]));

  const nothingIsLeft = async (page: Page, when: string) => {
    const found = await keys(page);
    expect(found, when).not.toContain(PLAYER);
    expect(await page.evaluate((key) => localStorage.getItem(key), OLD_BOX), when).toBe(old);
    return found;
  };

  await account.getByRole("button", { name: strings.auth.session.signOut, exact: true }).click();
  await expect(account).toHaveURL(/\/auth\/login/);
  expect(await nothingIsLeft(account, "right after signing out")).not.toContain(ACCOUNT_BOX);
  await expect.poll(() => playing(player)).toBe(false);
  await expect(player.getByTestId("player-slot")).toHaveCount(0);
  await player.waitForTimeout(6_000);
  expect(await nothingIsLeft(player, "six seconds later")).not.toContain(ACCOUNT_BOX);

  // The next student, while the tab of the first one is still open.
  const next = await signedIn(browser, LISTENER, computer);
  const theirs = (await box(next, ACCOUNT_BOX))!;
  expect(Object.keys(theirs)).not.toContain(lessonID(2, 8));
  await player.close({ runBeforeUnload: true });
  await next.waitForTimeout(500);
  await nothingIsLeft(next, "after the tab was closed");
  expect(Object.keys((await box(next, ACCOUNT_BOX))!)).not.toContain(lessonID(2, 8));
  await computer.close();

  // The first student has the place, up to the moment of signing out.
  const elsewhere = await signedIn(browser, STUDENT);
  await elsewhere.goto(`/series/${NAWAWI.slug}/8`);
  await expect(elsewhere.getByText(/هنكمّل من 15:0\d/)).toBeVisible();
  await elsewhere.context().close();
});

test("a visitor without an account sends no request more than before", async ({ page }) => {
  const asked: string[] = [];
  page.on("request", (request) => {
    const { pathname } = new URL(request.url());
    if (pathname.startsWith("/api/")) asked.push(`${request.method()} ${pathname.replace(/[0-9a-f-]{36}/, "{id}")}`);
  });
  const visit = async (path: string) => {
    asked.length = 0;
    await page.goto(path);
    await page.waitForLoadState("networkidle");
    return asked.filter((request) => request !== "GET /api/v1/live");
  };
  expect(await visit("/")).toEqual([]);
  expect(await visit(`/series/${NAWAWI.slug}`)).toEqual([]);
  expect(await visit(fifth.path)).toEqual([]);

  await play(page).click();
  await expect(pause(page)).toBeVisible();
  await seek(page, 600);
  await expect.poll(async () => (await box(page, OLD_BOX))?.[fifth.id]?.p, { timeout: 12_000 }).toBeGreaterThanOrEqual(605);
  await pause(page).click();
  await page.getByRole("button", { name: strings.public.lesson.markHeard }).click();
  await page.waitForTimeout(6_000);
  // The lesson that began is counted once, for everybody and without a cookie (spec 006, FR-042), and of a series that this
  // device listened to the page asks how many lessons there are (spec 003, FR-022).
  // Neither waits for the other, so either may be first.
  expect(asked.filter((request) => request !== "GET /api/v1/live").sort()).toEqual([
    `GET /api/v1/series/${encodeURIComponent(NAWAWI.slug)}/index`,
    "POST /api/v1/plays",
  ]);
  expect((await keys(page)).filter((key) => key.includes("account"))).toEqual([]);
});
