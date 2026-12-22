import type { Page } from "@playwright/test";
import { signedInAdmin } from "./admin-api";
import { lessonID, NAWAWI } from "./pages";
import { expect, test } from "./test";

/**
 * US3 — the sound goes on from page to page, and the device remembers (SC-004, FR-005, FR-018, FR-019,
 * FR-022, FR-024; research R8). The seeded sounds are silent files of the drawn lengths.
 */
test.use({ viewport: { width: 390, height: 844 } });

/** A lesson with a sound alone, so its player is there at once. */
const fifth = { path: `/series/${NAWAWI.slug}/5`, id: lessonID(2, 5) };

const position = (page: Page) => page.getByTestId("audio").evaluate((audio: HTMLAudioElement) => audio.currentTime);
const seekBar = (page: Page) => page.getByRole("slider", { name: "مكان التشغيل" });
/** The lessons of a series' page. */
const rows = (page: Page) => page.getByRole("main").getByRole("listitem");
const mini = (page: Page) => page.getByTestId("player-slot");
const play = (page: Page) => page.getByRole("button", { name: "تشغيل", exact: true });
const pause = (page: Page) => page.getByRole("button", { name: "إيقاف مؤقت" });

/** What the device has written down about a lesson. */
const remembered = (page: Page, id: string) =>
  page.evaluate(
    (lesson) => (JSON.parse(localStorage.getItem("alshimy.listening.v1") ?? "{}") as Record<string, { p: number; done: boolean }>)[lesson],
    id,
  );

test("the sound goes on through five pages without a gap", async ({ page }) => {
  await page.goto(fifth.path);
  await play(page).click();
  await expect.poll(() => position(page)).toBeGreaterThan(0.2);

  const nav = page.getByTestId("bottom-nav");
  const steps = [
    () => page.getByRole("link", { name: "رجوع للسلسلة" }).click(),
    () => page.getByRole("link", { name: "رجوع", exact: true }).click(),
    () => nav.getByRole("link", { name: "الرئيسية" }).click(),
    () => nav.getByRole("link", { name: "بحث" }).click(),
    () => nav.getByRole("link", { name: "السلاسل" }).click(),
  ];
  let before = await position(page);
  for (const [index, step] of steps.entries()) {
    const url = page.url();
    const started = Date.now();
    await step();
    await expect(page).not.toHaveURL(url);
    await expect.poll(() => position(page), { message: `page ${index + 1}` }).toBeGreaterThan(before + 0.1);
    const now = await position(page);
    // The element is the same one, and it kept the time: it neither started over nor waited.
    expect(now - before, `the sound waited on page ${index + 1}`).toBeGreaterThan((Date.now() - started) / 1000 - 0.75);
    before = now;
  }
});

test("a lost connection keeps the place, and a retry goes on from it", async ({ page }) => {
  await page.route("**/*.mp3", (route) => route.abort());
  await page.goto(fifth.path);
  await page.getByRole("button", { name: "تقديم 15 ثانية" }).click();
  await page.getByRole("button", { name: "تقديم 15 ثانية" }).click();
  await play(page).click();
  const alert = page.getByTestId("audio-panel").getByRole("alert");
  await expect(alert).toContainText("الصوت مش راضي يشتغل");
  await expect(page.getByTestId("audio-position")).toHaveText("0:30");

  await page.unroute("**/*.mp3");
  await alert.getByRole("button", { name: "حاول تاني" }).click();
  await expect.poll(() => position(page)).toBeGreaterThan(30);
  await expect(alert).toBeEmpty();
});

test("the place is written down while the sound plays, at a pause, and when the page goes away", async ({ page }) => {
  await page.goto(fifth.path);
  const bar = page.getByRole("slider", { name: "مكان التشغيل" });
  await play(page).click();
  await expect(pause(page)).toBeVisible();
  await bar.fill("600");
  await expect.poll(async () => (await remembered(page, fifth.id))?.p).toBeGreaterThanOrEqual(600);
  await expect.poll(async () => (await remembered(page, fifth.id))?.p, { timeout: 12_000 }).toBeGreaterThanOrEqual(605);
  await bar.fill("700");
  await pause(page).click();
  const place = Math.floor(await position(page));
  await expect.poll(async () => (await remembered(page, fifth.id))?.p).toBe(place);
  await play(page).click();
  await expect.poll(() => position(page)).toBeGreaterThan(place + 2);
  await page.goto("/auth/login");
  expect((await remembered(page, fifth.id)).p).toBeGreaterThanOrEqual(place + 2);
});

test("a reload goes on from the place, within five seconds of it", async ({ page }) => {
  await page.goto(fifth.path);
  await play(page).click();
  await expect(pause(page)).toBeVisible();
  await page.getByRole("slider", { name: "مكان التشغيل" }).fill("1200");
  await expect.poll(() => position(page)).toBeGreaterThan(1200.5);
  const before = await position(page);
  await page.reload();
  await expect.poll(() => position(page)).toBeGreaterThan(before - 5);
  expect(await position(page)).toBeLessThan(before + 5);
  await expect(play(page), "nothing starts by itself").toBeVisible();
});

test("a lesson that was hidden meanwhile is forgotten", async ({ page }) => {
  const title = "الحديث الخامس: من أحدث في أمرنا هذا";
  await page.goto(fifth.path);
  await play(page).click();
  await page.getByRole("slider", { name: "مكان التشغيل" }).fill("900");
  await expect.poll(async () => (await remembered(page, fifth.id))?.p).toBeGreaterThanOrEqual(900);

  const admin = await signedInAdmin();
  try {
    await admin.change("POST", `/items/${fifth.id}`, "/state", { state: "hidden" });
    const answer = page.waitForResponse((response) => response.url().endsWith(`/items/${fifth.id}/playback`));
    await page.goto("/auth/login");
    await page.goto("/series");
    expect((await answer).status()).toBe(404);
    await expect.poll(() => remembered(page, fifth.id)).toBeUndefined();
    expect(await page.evaluate(() => localStorage.getItem("alshimy.player.v1"))).toBeNull();
    await expect(page.getByText(title)).toHaveCount(0);
  } finally {
    await admin.change("POST", `/items/${fifth.id}`, "/state", { state: "published" });
    await admin.close();
  }
});

test("a lesson that has no sound for now keeps its place, and is offered again once it has one", async ({ page }) => {
  await page.goto(fifth.path);
  await play(page).click();
  await seekBar(page).fill("900");
  await expect.poll(async () => (await remembered(page, fifth.id))?.p).toBeGreaterThanOrEqual(900);

  const playback = `**/api/v1/items/${fifth.id}/playback`;
  await page.route(playback, async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), audio: null } });
  });
  const answer = page.waitForResponse(playback);
  await page.goto("/series");
  await (await answer).finished();
  await expect(mini(page)).toHaveCount(0);
  expect((await remembered(page, fifth.id)).p).toBeGreaterThanOrEqual(900);

  await page.unroute(playback);
  await page.reload();
  await expect(mini(page)).toContainText("الحديث الخامس");
});

test("the small player shows on other pages only, also at another lesson, and its place opens the lesson again", async ({ page }) => {
  await page.goto(fifth.path);
  await play(page).click();
  await seekBar(page).fill("760");
  await expect(mini(page), "the lesson's own page has the large player").toHaveCount(0);

  await page.getByRole("link", { name: "رجوع للسلسلة" }).click();
  await expect(mini(page)).toBeVisible();
  await expect(mini(page)).toContainText("الحديث الخامس: من أحدث في أمرنا هذا");
  await expect(mini(page)).toContainText(`12:4`);
  // It stands on the navigation, and the end of the page is not under it.
  const slot = (await mini(page).boundingBox())!;
  const nav = (await page.getByTestId("bottom-nav").boundingBox())!;
  expect(Math.abs(slot.y + slot.height - nav.y)).toBeLessThanOrEqual(1);
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  const last = (await rows(page).last().boundingBox())!;
  expect(last.y + last.height).toBeLessThanOrEqual(slot.y);

  const before = await position(page);
  await mini(page).getByRole("button", { name: "تقديم 15 ثانية" }).click();
  await expect.poll(() => position(page)).toBeGreaterThan(before + 14);
  await mini(page).getByRole("button", { name: "إيقاف مؤقت" }).click();
  await expect(mini(page).getByRole("button", { name: "تشغيل", exact: true })).toBeVisible();

  // Another lesson's page keeps the small player with the first one (Q15); its own page does not.
  await page.locator(`a[href$="/3"]`).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "الحديث الثالث: بني الإسلام على خمس" })).toBeVisible();
  await expect(mini(page)).toContainText("الحديث الخامس");
  await mini(page).getByRole("link", { name: /الحديث الخامس/ }).click();
  await expect(page).toHaveURL(/\/5$/);
  await expect(mini(page)).toHaveCount(0);
});

test("from 1024px the small player has the bar, the speed and a way to close it", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(fifth.path);
  await play(page).click();
  await seekBar(page).fill("600");
  await page.getByRole("link", { name: NAWAWI.title }).first().click();
  await expect(mini(page)).toBeVisible();
  await mini(page).getByRole("slider", { name: "مكان التشغيل" }).fill("900");
  await expect.poll(() => position(page)).toBeGreaterThanOrEqual(900);
  await mini(page).getByRole("button", { name: /السرعة/ }).click();
  await expect.poll(() => page.getByTestId("audio").evaluate((audio: HTMLAudioElement) => audio.playbackRate)).toBe(1.25);
  await mini(page).getByRole("button", { name: "إغلاق المشغّل" }).click();
  await expect(mini(page)).toHaveCount(0);
  expect(await page.evaluate(() => localStorage.getItem("alshimy.player.v1"))).toBeNull();
  expect((await remembered(page, fifth.id)).p, "the place stays").toBeGreaterThanOrEqual(900);
});

test("a sound that starts in one tab pauses the one in another", async ({ context }) => {
  const [first, second] = [await context.newPage(), await context.newPage()];
  await first.goto(fifth.path);
  await play(first).click();
  await expect.poll(() => position(first)).toBeGreaterThan(0.2);
  await second.goto(`/series/${NAWAWI.slug}/3`);
  await second.getByRole("tab", { name: "صوت فقط" }).click();
  // The small player of this tab holds the first lesson too, so there are two play buttons.
  await second.getByTestId("audio-panel").getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => position(second)).toBeGreaterThan(0.2);
  await expect(play(first)).toBeVisible();
  const stopped = await position(first);
  await expect.poll(() => position(second)).toBeGreaterThan(1);
  expect(await position(first)).toBe(stopped);
  await expect(pause(second)).toBeVisible();
});

test("a lesson left in the middle says where it goes on, and can start over", async ({ page }) => {
  await page.goto(fifth.path);
  await expect(page.getByTestId("resume")).toHaveCount(0);
  await play(page).click();
  await seekBar(page).fill("760");
  await pause(page).click();
  await expect.poll(async () => (await remembered(page, fifth.id))?.p).toBeGreaterThanOrEqual(760);

  // The next visit: once with the lesson in the player, and once after another lesson took it.
  await page.reload();
  await expect(page.getByTestId("resume")).toContainText("هنكمّل من 12:4");
  await page.evaluate(() => localStorage.removeItem("alshimy.player.v1"));
  await page.reload();
  await expect(page.getByTestId("resume")).toContainText("هنكمّل من 12:4");
  await expect(page.getByTestId("audio-position")).toContainText("12:4");
  await page.getByRole("button", { name: "من الأول" }).click();
  await expect(page.getByTestId("resume")).toHaveCount(0);
  await expect(play(page)).toBeFocused();
  await play(page).click();
  await expect.poll(() => position(page)).toBeGreaterThan(0.2);
  expect(await position(page)).toBeLessThan(30);

  await page.reload();
  await expect(page.getByTestId("resume")).toHaveCount(0);
});

test("the marks: heard by hand, and how far the series is", async ({ page }) => {
  const series = `/series/${NAWAWI.slug}`;
  await page.goto(series);
  await expect(page.getByRole("link", { name: "ابدأ من الدرس 1" })).toBeVisible();
  await expect(page.getByTestId("heard-bar")).toHaveCount(0);

  await page.goto(`${series}/1`);
  const mark = page.getByRole("button", { name: "علّم كمسموع" });
  await mark.click();
  const marked = page.getByRole("button", { name: "تم الاستماع" });
  await expect(marked).toHaveAttribute("aria-pressed", "true");
  await page.goto(series);
  await expect(page.getByTestId("heard-bar")).toContainText(`سمعت 1 من ${NAWAWI.lessons}`);
  await expect(page.getByRole("link", { name: "أكمل من الدرس 2" })).toHaveAttribute("href", /\/2$/);
  await expect(rows(page).first()).toContainText("سمعته");

  await page.goto(fifth.path);
  await play(page).click();
  await seekBar(page).fill("600");
  await expect.poll(async () => (await remembered(page, fifth.id))?.p).toBeGreaterThanOrEqual(600);
  await page.goto(series);
  await expect(rows(page).nth(4)).toContainText("بدأته");

  await page.goto(`${series}/1`);
  await marked.click();
  await expect(mark).toHaveAttribute("aria-pressed", "false");
  await page.goto(series);
  await expect(page.getByTestId("heard-bar")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "ابدأ من الدرس 1" })).toBeVisible();
});

/** Lets the lesson of the page play its last second. */
async function playToTheEnd(page: Page) {
  await play(page).click();
  await expect(pause(page)).toBeVisible();
  await seekBar(page).fill(await seekBar(page).evaluate((bar: HTMLInputElement) => String(Number(bar.max) - 1)));
  await expect(play(page)).toBeVisible();
}

test("at the end of a lesson the sound stops, the lesson is heard, and the next one is only offered", async ({ page }) => {
  await page.goto(fifth.path);
  await playToTheEnd(page);
  const offer = page.getByTestId("next-lesson");
  await expect(offer).toContainText("الدرس التالي");
  await expect(page.getByRole("button", { name: "تم الاستماع" })).toBeVisible();
  expect((await remembered(page, fifth.id)).done).toBe(true);
  expect(await page.getByTestId("audio").evaluate((audio: HTMLAudioElement) => audio.paused), "it does not start by itself").toBe(true);

  // On another page the small player offers it.
  await page.getByRole("link", { name: "رجوع للسلسلة" }).click();
  await expect(mini(page)).toContainText("الدرس التالي");
  await page.goBack();
  await offer.getByRole("button", { name: "شغّل الدرس التالي" }).click();
  await expect(page).toHaveURL(/\/6$/);
  await expect(pause(page)).toBeVisible();
  await expect.poll(() => position(page)).toBeGreaterThan(0.2);
});

test("after the last lesson nothing is offered, and the small player goes away", async ({ page }) => {
  await page.goto(`/series/${NAWAWI.slug}/${NAWAWI.lessons}`);
  const audioTab = page.getByRole("tab", { name: "صوت فقط" });
  if (await audioTab.count()) await audioTab.click();
  await playToTheEnd(page);
  await expect(page.getByRole("button", { name: "تم الاستماع" })).toBeVisible();
  await expect(page.getByTestId("next-lesson")).toHaveCount(0);
  await page.getByRole("link", { name: "رجوع للسلسلة" }).click();
  await expect(page.getByTestId("heard-bar")).toContainText(`سمعت 1 من ${NAWAWI.lessons}`);
  await expect(mini(page)).toHaveCount(0);
});
