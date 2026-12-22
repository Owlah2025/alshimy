import { expect, type BrowserContext, type Page, type TestInfo } from "@playwright/test";
import { ADMIN } from "../session/principals";
import { ADMIN_PAGE_PACE_MS, signInWithSeededSession } from "../session/sign-in";

/**
 * Shared by the review pictures (screenshots.spec.ts) and the layout baselines (baselines.spec.ts),
 * so both photograph a page in exactly the same state: the clock is fixed, motion is reduced (the
 * project), the stored theme is cleared so the project's colour scheme decides it, and the shot
 * waits for the fonts. Admin pages are opened signed in as the seeded admin, paced to stay inside the
 * API's session limit.
 */
export const FIXED_CLOCK = new Date("2026-12-18T09:00:00+02:00");

/**
 * A route ending in `#menu` means that page with the menu open (`/#menu`, the Menu artboard, and
 * `/admin#menu`, the admin sections). The menu button exists only below 1024 px, so such a picture is taken at 390 px alone.
 */
const MENU_SUFFIX = "#menu";

/**
 * A bulk-audio route ending in `#files` is photographed with these files chosen, one of each match
 * state (spec 002, US3).
 */
const FILES_SUFFIX = "#files";
const FILES = ["أبي شجاع 01.mp3", "أبي شجاع ٠٤.mp3", "abi-shuja-05.mp3", "abi-shuja-05-new.mp3", "تسجيل بدون رقم.mp3"];

export function opensMenu(route: string): boolean {
  return route.endsWith(MENU_SUFFIX);
}

function pathOf(route: string): string {
  return route.replace(/#.*$/, "") || "/";
}

const RECORD_ID = /[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}/g;

/**
 * `/` → `home`, `/admin/settings` → `admin-settings`, `/#menu` → `home-menu`; the seeded record of a
 * path is `one`: `/admin/series/<id>?lesson=4` → `admin-series-one-lesson-4`.
 */
export function pageName(route: string): string {
  const trimmed = pathOf(route).replace(RECORD_ID, "one").replace(/^\/+|\/+$/g, "");
  const name = trimmed === "" ? "home" : trimmed.replace(/[^a-zA-Z0-9]+/g, "-");
  return opensMenu(route) ? `${name}-menu` : name;
}

/** `home-390-light.png`: the name a picture of `route` has in this project. */
export function pictureName(route: string, testInfo: TestInfo): string {
  const viewport = testInfo.project.use.viewport!;
  const theme = testInfo.project.use.colorScheme === "dark" ? "dark" : "light";
  return `${pageName(route)}-${viewport.width}-${theme}.png`;
}

export async function openForPicture(context: BrowserContext, route: string): Promise<Page> {
  const path = pathOf(route);
  if (path.startsWith("/admin")) await new Promise((resolve) => setTimeout(resolve, ADMIN_PAGE_PACE_MS));
  const page = path.startsWith("/admin") ? await signInWithSeededSession(context, ADMIN) : await context.newPage();
  await page.clock.setFixedTime(FIXED_CLOCK);
  // next-themes follows the device unless a choice is stored; store none, so the project's colour
  // scheme decides the theme.
  await page.addInitScript(() => window.localStorage.removeItem("alshimy-theme"));

  const response = await page.goto(path, { waitUntil: "networkidle" });
  expect(response?.status(), route).toBeLessThan(400);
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
  if (route.endsWith(FILES_SUFFIX)) {
    const files = FILES.map((name) => ({ name, mimeType: "audio/mpeg", buffer: Buffer.alloc(1_500_000) }));
    await page.getByTestId("drop-zone").locator('input[type="file"]').setInputFiles(files);
    await expect(page.getByTestId("bulk-table").getByRole("row")).toHaveCount(FILES.length + 1);
  }
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  return page;
}
