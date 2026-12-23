import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { LISTENED, NAWAWI, PUBLIC_PAGES } from "./pages";
import { expect, test } from "./test";

/** Accessibility of every public page: axe at WCAG 2.2 AA in both themes on a phone and a desktop (FR-037). */

const WCAG = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const VIEWPORTS = [{ width: 390, height: 844 }, { width: 1440, height: 900 }];

async function expectAccessible(page: Page, label: string) {
  const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), label).toEqual([]);
  // The page never scrolls sideways; a row of chips scrolls inside its own box.
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
}

/** What a page shows only after a press. */
const OPENED: Record<string, (page: Page) => Promise<void>> = {
  [`/series/${NAWAWI.slug}/3`]: async (page) => {
    await page.getByRole("tab", { name: "صوت فقط" }).click();
    await expect(page.getByRole("button", { name: "تشغيل", exact: true })).toBeVisible();
    await expectAccessible(page, "a lesson with its sound");
    await page.getByRole("button", { name: "مشاركة", exact: true }).click();
    await expect(page.getByTestId("share-menu")).toBeVisible();
    await expectAccessible(page, "the share menu");
  },
  "/search": async (page) => {
    for (const [word, answer] of [["الصلاة", /^لقينا/], ["زلزال", /^مفيش نتايج/]] as const) {
      await page.getByRole("searchbox").fill(word);
      await expect(page.getByText(answer).first()).toBeVisible();
      await expectAccessible(page, `the results for ${word}`);
    }
  },
};

for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`${colorScheme} theme`, () => {
    test.use({ colorScheme });
    for (const { path } of PUBLIC_PAGES) {
      test(`${path} has no violation`, async ({ page }) => {
        test.slow();
        for (const viewport of VIEWPORTS) {
          await page.setViewportSize(viewport);
          await page.goto(path);
          await expectAccessible(page, `${path} at ${viewport.width}px`);
          await OPENED[path]?.(page);
        }
      });
    }

    test("a device that listened: the small player, the marks and the resume line have no violation", async ({ page }) => {
      test.slow();
      await page.addInitScript((entries) => entries.forEach(([key, value]) => localStorage.setItem(key, value)), LISTENED);
      const series = `/series/${NAWAWI.slug}`;
      for (const viewport of VIEWPORTS) {
        await page.setViewportSize(viewport);
        await page.goto(series);
        await expect(page.getByTestId("heard-bar")).toBeVisible();
        await expect(page.getByTestId("player-slot")).toBeVisible();
        await expectAccessible(page, `the marks and the small player at ${viewport.width}px`);
        await page.goto(`${series}/3`);
        await expect(page.getByTestId("resume")).toBeVisible();
        await expectAccessible(page, `the resume line at ${viewport.width}px`);
      }
    });
  });
}
