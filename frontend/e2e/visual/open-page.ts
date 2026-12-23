import fs from "node:fs";
import { join } from "node:path";
import { expect, type BrowserContext, type Page, type TestInfo } from "@playwright/test";
import { LISTENED } from "../public/pages";
import { ADMIN } from "../session/principals";
import { ADMIN_PAGE_PACE_MS, issueSession, signInWithSeededSession } from "../session/sign-in";
import { MAINTENANCE, opensMenu, type Picture } from "./pages";

/**
 * Shared by the review pictures (screenshots.spec.ts) and the layout baselines (baselines.spec.ts),
 * so both photograph a page in exactly the same state: the clock is fixed, motion is reduced (the
 * project), the stored theme is cleared so the project's colour scheme decides it, and the shot
 * waits for the fonts. Admin pages are opened signed in as the seeded admin, paced to stay inside the
 * API's session limit.
 */
export const FIXED_CLOCK = new Date("2026-12-18T09:00:00+02:00");

/**
 * A bulk-audio route ending in `#files` is photographed with these files chosen, one of each match
 * state (spec 002, US3).
 */
const FILES_SUFFIX = "#files";
const FILES = ["أبي شجاع 01.mp3", "أبي شجاع ٠٤.mp3", "abi-shuja-05.mp3", "abi-shuja-05-new.mp3", "تسجيل بدون رقم.mp3"];

function pathOf(route: string): string {
  return route.replace(/#.*$/, "") || "/";
}

export const MAINTENANCE_FILE = join(__dirname, "..", "..", "..", "deploy", "caddy", MAINTENANCE);

/** `home-390-light.png`: the name a picture has in this project. */
export function pictureName(picture: Picture, testInfo: TestInfo): string {
  const viewport = testInfo.project.use.viewport!;
  const theme = testInfo.project.use.colorScheme === "dark" ? "dark" : "light";
  return `${picture.name}-${viewport.width}-${theme}.png`;
}

/**
 * The rows of the sessions list are real: their times are the server's and every admin picture adds
 * one. The picture keeps this device and one other, with fixed times in the same writing.
 */
async function holdOwnSessionsStill(page: Page): Promise<void> {
  await page.getByTestId("own-sessions").evaluate((list) => {
    const rows = Array.from(list.children);
    const here = rows.find((row) => row.textContent?.includes("الجهاز ده"));
    const other = rows.find((row) => row !== here);
    if (!here || !other) throw new Error("The list of sessions does not show this device and another one.");
    const write = (row: Element, times: [string, string]) =>
      row.querySelectorAll("span.block").forEach((line, index) => {
        line.textContent = `${index === 0 ? "دخلت" : "آخر استخدام"} ${times[index]}`;
      });
    write(here, ["18\u200f/12\u200f/2026، 8:10 ص", "18\u200f/12\u200f/2026، 8:58 ص"]);
    write(other, ["18\u200f/12\u200f/2026، 7:40 ص", "18\u200f/12\u200f/2026، 7:52 ص"]);
    list.replaceChildren(here, other);
  });
}

export async function openForPicture(context: BrowserContext, { route, status = 200 }: Picture): Promise<Page> {
  if (route === MAINTENANCE) {
    const page = await context.newPage();
    await page.setContent(fs.readFileSync(MAINTENANCE_FILE, "utf-8"));
    return page;
  }
  const path = pathOf(route);
  if (path.startsWith("/admin")) await new Promise((resolve) => setTimeout(resolve, ADMIN_PAGE_PACE_MS));
  // «الأجهزة المفتوح عليها حسابك» needs another device to show.
  if (path.endsWith("tab=admins")) issueSession(ADMIN);
  const page = path.startsWith("/admin") ? await signInWithSeededSession(context, ADMIN) : await context.newPage();
  await page.clock.setFixedTime(FIXED_CLOCK);
  // next-themes follows the device unless a choice is stored; store none, so the project's colour
  // scheme decides the theme.
  await page.addInitScript(() => window.localStorage.removeItem("alshimy-theme"));

  if (route.endsWith("#listened")) {
    await page.addInitScript((entries) => entries.forEach(([key, value]) => window.localStorage.setItem(key, value)), LISTENED);
  }

  if (route.endsWith("#asked")) {
    await page.addInitScript(() => {
      window.humanCheckPlan = { asks: true };
      // The box comes after the page and moves what is below it. Painted before and after, the edge of one letter had
      // another shade in 8 of 60 pictures; so nothing is painted until the box is there.
      const unpainted = new CSSStyleSheet();
      unpainted.replaceSync("body { visibility: hidden !important; }");
      document.adoptedStyleSheets = [unpainted];
    });
  }

  const response = await page.goto(path, { waitUntil: "networkidle" });
  expect(response?.status(), route).toBe(status);
  if (opensMenu(route)) {
    const admin = path.startsWith("/admin");
    await page.getByTestId(admin ? "admin-menu-button" : "menu-button").click();
    const drawer = page.getByTestId(admin ? "admin-menu" : "menu-drawer");
    await expect(drawer).toBeVisible();
    // Two runs gave different bytes until the shot waited for the drawer and its backdrop to finish
    // opening, and the pointer left the menu button's spot (now an empty part of the drawer).
    await page.evaluate(() =>
      Promise.all(
        document
          .getAnimations()
          .filter((animation) => animation.effect?.getComputedTiming().endTime !== Infinity)
          .map((animation) => animation.finished.catch(() => undefined)),
      ),
    );
    await page.mouse.move(195, 720);
  }
  if (route.endsWith("#asked")) {
    const box = page.getByTestId("human-check").getByRole("button", { includeHidden: true });
    await box.waitFor({ state: "attached" });
    await page.evaluate(async () => {
      await document.fonts.ready;
      document.adoptedStyleSheets = [];
    });
    await expect(box).toBeVisible();
  }
  if (route.endsWith("#audio")) {
    await page.getByRole("tab", { name: "صوت فقط" }).click();
    await expect(page.getByRole("button", { name: "تشغيل", exact: true })).toBeVisible();
  }
  if (route.endsWith("#ended")) {
    await page.getByRole("tab", { name: "صوت فقط" }).click();
    await page.getByRole("button", { name: "تشغيل", exact: true }).click();
    await expect(page.getByRole("button", { name: "إيقاف مؤقت" })).toBeVisible();
    await page.getByRole("slider", { name: "مكان التشغيل" }).fill("2534");
    await expect(page.getByTestId("next-lesson")).toBeVisible();
    await page.evaluate(() => window.scrollTo(0, 0));
    await page.mouse.move(0, 0);
  }
  if (route.endsWith("#share")) {
    await page.getByRole("button", { name: "مشاركة", exact: true }).click();
    await expect(page.getByTestId("share-menu")).toBeVisible();
  }
  if (route.endsWith("#cancelled")) {
    await page.getByRole("button", { name: "تعديل شرح متن أبي شجاع (الخميس)" }).click();
    await expect(page.getByTestId("schedule-form")).toBeVisible();
  }
  if (route.endsWith(FILES_SUFFIX)) {
    const files = FILES.map((name) => ({ name, mimeType: "audio/mpeg", buffer: Buffer.alloc(1_500_000) }));
    await page.getByTestId("drop-zone").locator('input[type="file"]').setInputFiles(files);
    await expect(page.getByTestId("bulk-table").getByRole("row")).toHaveCount(FILES.length + 1);
  }
  if (path.endsWith("tab=admins")) await holdOwnSessionsStill(page);
  if (route.endsWith("#own-sessions")) {
    await page.getByRole("button", { name: "خروج من كل الأجهزة" }).scrollIntoViewIfNeeded();
  }
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  return page;
}
