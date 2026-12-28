import type { Page } from "@playwright/test";
import { expect, test } from "./test";

/**
 * US1 — the public layout (`contracts/ui-routes.md`; Main, Menu, NavBar and HomeDesktop artboards).
 */

const PHONE = { width: 390, height: 844 };
const DESKTOP = { width: 1440, height: 900 };

/** Sections whose features are not built: no link and no page (spec 009, FR-008). `/verify` comes with the awards (008). */
const unbuiltRoutes = ["/verify/ALS-IJ-0000-000000"];

async function activeBottomItem(page: Page): Promise<string | null> {
  const active = page.getByTestId("bottom-nav").locator('[aria-current="page"]');
  if ((await active.count()) === 0) return null;
  return (await active.innerText()).trim();
}

test.describe("on a phone", () => {
  test.use({ viewport: PHONE });

  test("shows the mobile header and the bottom navigation with the right item active", async ({ page }) => {
    await page.goto("/");
    await expect(page.locator("html")).toHaveAttribute("lang", "ar");
    await expect(page.locator("html")).toHaveAttribute("dir", "rtl");
    await expect(page.getByTestId("site-header")).toBeVisible();
    await expect(page.getByTestId("desktop-header")).toBeHidden();
    await expect(page.getByTestId("bottom-nav")).toBeVisible();
    expect(await activeBottomItem(page)).toBe("الرئيسية");

    await page.goto("/series");
    expect(await activeBottomItem(page)).toBe("السلاسل");
    await page.goto("/lectures");
    expect(await activeBottomItem(page)).toBe("السلاسل");
    await page.goto("/search");
    expect(await activeBottomItem(page)).toBe("بحث");
    await page.goto("/ask");
    expect(await activeBottomItem(page)).toBe("اسأل الشيخ");
    await page.goto("/schedule");
    expect(await activeBottomItem(page)).toBeNull();
  });

  test("hides the player slot while nothing plays", async ({ page }) => {
    await page.goto("/");
    await expect(page.getByTestId("player-slot")).toBeHidden();
  });

  test("opens the menu from the button and closes it by button, Escape and an outside tap", async ({ page }) => {
    await page.goto("/");
    const trigger = page.getByTestId("menu-button");
    const drawer = page.getByTestId("menu-drawer");

    await trigger.click();
    await expect(drawer).toBeVisible();
    // The eight open sections and, in the same list, the admin entry. Under it the buttons «حسابي» and «اسأل الشيخ».
    await expect(drawer.getByRole("navigation", { name: "أقسام الموقع" }).getByRole("link")).toHaveCount(9);
    await expect(drawer.getByRole("link")).toHaveCount(11);
    // Nobody has signed in on this device, so the way to an account is the way in (007, R6).
    await expect(drawer.getByRole("link", { name: "حسابي" })).toHaveAttribute("href", "/auth/login");
    await expect(drawer.getByRole("link", { name: "سؤال وجواب" })).toHaveAttribute("href", "/qa");
    await expect(drawer.getByRole("link", { name: "الاختبارات" })).toHaveAttribute("href", "/exams");
    await expect(drawer.getByRole("link", { name: "اسأل الشيخ" })).toHaveAttribute("href", "/ask");
    await expect(drawer.getByRole("switch", { name: "الوضع الداكن" })).toBeVisible();
    await expect(drawer.getByRole("link", { name: /لوحة التحكم/ })).toBeVisible();

    await drawer.getByRole("button", { name: "إغلاق القائمة" }).click();
    await expect(drawer).toBeHidden();
    await expect(trigger).toBeFocused();

    await trigger.click();
    await expect(drawer).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(drawer).toBeHidden();
    await expect(trigger).toBeFocused();

    // The drawer is as wide as this phone, so the tap beside it needs a wider screen. It opens from the
    // right (RTL start side); a tap on the overlay to its left closes it.
    await page.setViewportSize({ width: 600, height: PHONE.height });
    await trigger.click();
    await expect(drawer).toBeVisible();
    expect((await drawer.boundingBox())!.x).toBeGreaterThan(100);
    await page.mouse.click(5, PHONE.height / 2);
    await expect(drawer).toBeHidden();
    await expect(trigger).toBeFocused();
  });

  test("keeps the theme the visitor picked across a reload", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await page.goto("/");
    await page.getByTestId("menu-button").click();
    const toggle = page.getByTestId("dark-mode-switch");
    await expect(toggle).toHaveAttribute("aria-checked", "false");
    await toggle.click();
    await expect(page.locator("html")).toHaveClass(/dark/);
    await expect(toggle).toHaveAttribute("aria-checked", "true");

    await page.reload();
    await expect(page.locator("html")).toHaveClass(/dark/);

    await page.getByTestId("menu-button").click();
    await page.getByTestId("dark-mode-switch").click();
    await expect(page.locator("html")).not.toHaveClass(/dark/);
    await page.reload();
    await expect(page.locator("html")).not.toHaveClass(/dark/);
  });
});

test.describe("on a desktop", () => {
  test.use({ viewport: DESKTOP });

  test("shows the desktop header with the active underline and no bottom navigation", async ({ page }) => {
    await page.goto("/");
    const header = page.getByTestId("desktop-header");
    await expect(header).toBeVisible();
    await expect(page.getByTestId("site-header")).toBeHidden();
    await expect(page.getByTestId("bottom-nav")).toBeHidden();
    await expect(header.getByRole("navigation").getByRole("link")).toHaveCount(6);
    await expect(header.getByRole("navigation").getByRole("link", { name: "سؤال وجواب" })).toHaveAttribute("href", "/qa");
    await expect(header.locator('[aria-current="page"]')).toHaveText("الرئيسية");
    await expect(header.getByRole("link", { name: "اسأل الشيخ" })).toHaveAttribute("href", "/ask");
    await expect(header.getByRole("link", { name: "حسابي" })).toHaveAttribute("href", "/auth/login");

    await page.goto("/about");
    await expect(page.getByTestId("desktop-header").locator('[aria-current="page"]')).toHaveText("عن الشيخ");
    await page.goto("/search");
    await expect(page.getByTestId("desktop-header").locator('[aria-current="page"]')).toHaveCount(0);
  });

  test("puts the page in the 1200px container", async ({ page }) => {
    await page.goto("/series");
    const box = (await page.locator("#main > div").first().boundingBox())!;
    expect(box.width).toBeLessThanOrEqual(1200);
    expect(Math.abs(box.x + box.width / 2 - DESKTOP.width / 2)).toBeLessThanOrEqual(1);
  });
});

test.describe("routes", () => {
  test("/en and /en/x answer 404", async ({ page }) => {
    for (const path of ["/en", "/en/x"]) {
      const response = await page.goto(path);
      expect(response?.status(), path).toBe(404);
    }
  });

  test("a section that is not built is an unknown address, with the layout around it, and no page links to it", async ({ page }) => {
    await page.setViewportSize(PHONE);
    for (const path of unbuiltRoutes) {
      const response = await page.goto(path);
      expect(response?.status(), path).toBe(404);
      await expect(page.getByTestId("site-header"), path).toBeVisible();
      await expect(page.getByTestId("site-footer"), path).toBeVisible();
      await expect(page.locator("main#main"), path).toHaveCount(1);
    }
    for (const path of ["/", "/about", "/schedule"]) {
      await page.goto(path);
      for (const unbuilt of unbuiltRoutes) await expect(page.locator(`a[href="${unbuilt}"]`), `${path} to ${unbuilt}`).toHaveCount(0);
    }
  });
});

test.describe("the styleguide", () => {
  // The development server serves it; production hides it (unit test: src/lib/styleguide.test.ts,
  // and the Lighthouse run's production build answers 404 for it).
  test("/styleguide renders the Tokens sections in development", async ({ page }) => {
    const response = await page.goto("/styleguide");
    expect(response?.status()).toBe(200);
    const guide = page.getByTestId("styleguide");
    await expect(guide).toBeVisible();
    for (const heading of [
      "الألوان · الوضع الفاتح",
      "الوضع الداكن",
      "من جريدكس لموقع الشيخ",
      "الخطوط",
      "الزوايا والمسافات",
      "الأيكونات · Lucide outline · سُمك 1.75",
      "المكوّنات",
      "قواعد",
    ]) {
      await expect(guide.getByRole("heading", { name: heading, level: 2 })).toBeVisible();
    }
  });
});
