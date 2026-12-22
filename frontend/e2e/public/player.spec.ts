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
