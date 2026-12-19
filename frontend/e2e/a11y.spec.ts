import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/**
 * US1 — accessibility (SC-005): axe at WCAG 2.2 AA on the shell's pages in both themes, the skip
 * link, and 44px targets in the header, the bottom navigation and the admin sidebar.
 */

const WCAG = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const PHONE = { width: 390, height: 844 };
const DESKTOP = { width: 1440, height: 900 };

async function expectNoViolations(page: Page, label: string) {
  const result = await new AxeBuilder({ page }).withTags(WCAG).analyze();
  const summary = result.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`);
  expect(summary, label).toEqual([]);
}

for (const scheme of ["light", "dark"] as const) {
  test.describe(`${scheme} theme`, () => {
    test.use({ colorScheme: scheme });

    for (const path of ["/", "/series", "/auth/login"]) {
      test(`${path} has no WCAG 2.2 AA violations on a phone and a desktop`, async ({ page }) => {
        for (const viewport of [PHONE, DESKTOP]) {
          await page.setViewportSize(viewport);
          await page.goto(path);
          await expectNoViolations(page, `${path} at ${viewport.width}px, ${scheme}`);
        }
      });
    }

    test("/admin signed in as the seeded admin has no WCAG 2.2 AA violations", async ({ context }) => {
      const page = await signInWithSeededSession(context, ADMIN);
      for (const viewport of [PHONE, DESKTOP]) {
        await page.setViewportSize(viewport);
        await page.goto("/admin");
        await expect(page.getByTestId("admin-sidebar")).toBeVisible();
        await expectNoViolations(page, `/admin at ${viewport.width}px, ${scheme}`);
      }
    });
  });
}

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
});
