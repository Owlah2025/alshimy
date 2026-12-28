import fs from "node:fs";
import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { expect, test } from "./test";
import { ADMIN, EXAMINED, SEEDED_ITEM_ID, SEEDED_SERIES_ID } from "./session/principals";
import { ADMIN_PAGE_PACE_MS, signInWithSeededSession } from "./session/sign-in";
import { MAINTENANCE_FILE } from "./visual/open-page";

/**
 * US1 — accessibility (SC-005): axe at WCAG 2.2 AA on the shell's pages in both themes, the skip
 * link, and 44px targets in the header, the bottom navigation and the admin sidebar.
 */

const WCAG = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const PHONE = { width: 390, height: 844 };
const DESKTOP = { width: 1440, height: 900 };

/** The admin area, and the pages spec 002 added to it, with the seeded content. */
const ADMIN_PAGES = [
  "/admin",
  "/admin/series",
  "/admin/series?tab=items",
  "/admin/series?tab=taxonomy",
  "/admin/series?tab=trash",
  "/admin/series/new",
  `/admin/series/${SEEDED_SERIES_ID}?lesson=4`,
  `/admin/series/${SEEDED_SERIES_ID}/bulk-audio`,
  "/admin/items/new",
  "/admin/import",
  "/admin/questions",
  "/admin/exams",
  `/admin/exams/${SEEDED_SERIES_ID}`,
  "/admin/grading",
  `/admin/items/${SEEDED_ITEM_ID}`,
  "/admin/settings",
  "/admin/settings?tab=admins",
  "/admin/settings?tab=channels",
  "/admin/settings?tab=questions",
  "/admin/settings?tab=schedule",
  "/admin/settings?tab=students",
  `/admin/students/${EXAMINED.graded.accountID}`,
];

async function expectNoViolations(page: Page, label: string) {
  const result = await new AxeBuilder({ page }).withTags(WCAG).analyze();
  const summary = result.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`);
  expect(summary, label).toEqual([]);
}

for (const scheme of ["light", "dark"] as const) {
  test.describe(`${scheme} theme`, () => {
    test.use({ colorScheme: scheme });

    // Caddy's own page while the site is closed for a release (spec 009, D8).
    test("the maintenance page has no WCAG 2.2 AA violations on a phone and a desktop", async ({ page }) => {
      for (const viewport of [PHONE, DESKTOP]) {
        await page.setViewportSize(viewport);
        await page.setContent(fs.readFileSync(MAINTENANCE_FILE, "utf-8"));
        await expectNoViolations(page, `maintenance at ${viewport.width}px, ${scheme}`);
      }
    });

    for (const path of ["/", "/series", "/auth/login"]) {
      test(`${path} has no WCAG 2.2 AA violations on a phone and a desktop`, async ({ page }) => {
        for (const viewport of [PHONE, DESKTOP]) {
          await page.setViewportSize(viewport);
          await page.goto(path);
          await expectNoViolations(page, `${path} at ${viewport.width}px, ${scheme}`);
        }
      });
    }

    for (const path of ADMIN_PAGES) {
      test(`${path} signed in as the seeded admin has no WCAG 2.2 AA violations`, async ({ context }) => {
        const page = await signInWithSeededSession(context, ADMIN);
        // One load serves both widths, paced: each admin page costs several of the 60 session lookups
        // a minute that the API allows one address.
        await page.waitForTimeout(ADMIN_PAGE_PACE_MS);
        await page.goto(path);
        for (const viewport of [PHONE, DESKTOP]) {
          await page.setViewportSize(viewport);
          await expect(page.getByTestId(viewport === PHONE ? "admin-header" : "admin-sidebar")).toBeVisible();
          await expectNoViolations(page, `${path} at ${viewport.width}px, ${scheme}`);
          // A wide table scrolls inside its own box; the page itself never scrolls sideways.
          const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
          expect(overflow, `${path} at ${viewport.width}px is as wide as the screen`).toBeLessThanOrEqual(0);
        }
      });
    }
  });
}

test("the styleguide is as wide as a phone; its wide sections scroll inside their own box", async ({ page }) => {
  await page.setViewportSize(PHONE);
  await page.goto("/styleguide");
  await expect(page.getByTestId("styleguide")).toBeVisible();
  const wide = await page.evaluate(() => {
    const clipped = (element: Element) => {
      for (let box = element.parentElement; box; box = box.parentElement) {
        if (getComputedStyle(box).overflowX !== "visible") return true;
      }
      return false;
    };
    return [...document.querySelectorAll("main *")]
      .filter((element) => {
        const { left, right } = element.getBoundingClientRect();
        return (left < -1 || right > window.innerWidth + 1) && !clipped(element);
      })
      .map((element) => `${element.tagName} ${element.className}`);
  });
  expect(wide).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
});

test("the skip link is the first stop and jumps to the main content", async ({ page }) => {
  await page.setViewportSize(PHONE);
  await page.goto("/series");
  await page.keyboard.press("Tab");
  const skip = page.getByRole("link", { name: "تخطَّ إلى المحتوى" });
  await expect(skip).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#main$/);
});

async function expectTargets(page: Page, container: string) {
  const targets = page.getByTestId(container).locator("a, button");
  const count = await targets.count();
  expect(count, container).toBeGreaterThan(0);
  for (let index = 0; index < count; index += 1) {
    const box = await targets.nth(index).boundingBox();
    if (!box) continue;
    expect(box.height, `${container} target ${index} height`).toBeGreaterThanOrEqual(44);
    expect(box.width, `${container} target ${index} width`).toBeGreaterThanOrEqual(44);
  }
}

test("header, bottom navigation and admin sidebar targets are at least 44px", async ({ context }) => {
  const page = await context.newPage();
  await page.setViewportSize(PHONE);
  await page.goto("/");
  await expectTargets(page, "site-header");
  await expectTargets(page, "bottom-nav");

  const admin = await signInWithSeededSession(context, ADMIN);
  await admin.setViewportSize(DESKTOP);
  await admin.goto("/admin");
  await expectTargets(admin, "admin-sidebar");
  await admin.setViewportSize(PHONE);
  await expectTargets(admin, "admin-header");
  await admin.getByTestId("admin-menu-button").click();
  await expectTargets(admin, "admin-menu");
  await expectNoViolations(admin, "the open admin menu at 390px");
});
