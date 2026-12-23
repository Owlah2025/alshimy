import { PUBLIC_PAGES } from "./pages";
import { expect, test } from "./test";

/** US8 of spec 004 — «الخصوصية», and the way to it from the end of every public page (FR-038). */

test("the page names what the site keeps, YouTube's rules and the address to write to", async ({ page }) => {
  await page.goto("/privacy");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 2 })).toHaveText([
    "المشاهدة والاستماع بدون حساب",
    "ما يبقى على جهازك",
    "لو أنشأت حسابًا",
    "سجلات الخادم",
    "يوتيوب وفيسبوك",
    "خدمات نستخدمها",
    "للتواصل",
  ]);
  await expect(main).toContainText("YouTube API Services");
  await expect(main.getByRole("link", { name: "شروط خدمة يوتيوب" })).toHaveAttribute("href", "https://www.youtube.com/t/terms");
  await expect(main.getByRole("link", { name: "سياسة خصوصية جوجل" })).toHaveAttribute("href", "https://policies.google.com/privacy");
  // The address of the run's environment (global-setup.ts).
  await expect(main.getByRole("link", { name: "contact@alshimy.test" })).toHaveAttribute("href", "mailto:contact@alshimy.test");
});

test("the end of every public page leads to it, and no other page has the address", async ({ page }) => {
  test.setTimeout(90_000);
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 844 });
    for (const { path } of PUBLIC_PAGES) {
      await page.goto(path);
      await expect(page.getByTestId("site-footer").getByRole("link", { name: "الخصوصية" }).filter({ visible: true }), path).toHaveCount(1);
      if (path !== "/privacy") expect(await page.content(), path).not.toContain("contact@alshimy.test");
    }
  }
  await page.getByTestId("site-footer").getByRole("link", { name: "الخصوصية" }).filter({ visible: true }).click();
  await expect(page).toHaveURL("/privacy");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("الخصوصية");
});

test("the site map has it", async ({ page }) => {
  expect(await (await page.request.get("/sitemap.xml")).text()).toMatch(/\/privacy<\/loc>/);
});
