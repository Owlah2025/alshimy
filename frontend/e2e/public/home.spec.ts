import { NAWAWI, TAWHID } from "./pages";
import { expect, test } from "./test";

/** US4 — the front page shows what is new (FR-012, FR-013; Main and HomeDesktop artboards). */

test("the parts stand in the order of the design, and nothing is empty", async ({ page }) => {
  await page.goto("/");
  await expect(page).toHaveTitle("موقع الشيخ أحمد بن علي الشيمي");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1 })).toHaveText(TAWHID.title);
  await expect(main.getByRole("heading", { level: 2 })).toHaveText(["السلاسل الجارية", "آخر الدروس", "دروس هذا الأسبوع", "تصفّح حسب العلم"]);
  // The card of اسأل الشيخ waits for its form (Q5), and a view has one gold button.
  await expect(main.getByText("اسأل الشيخ")).toHaveCount(0);
  await expect(main.locator(".bg-sh-gold-500")).toHaveCount(1);
  await expect(main.getByRole("link", { name: "ابدأ السلسلة" })).toHaveAttribute("href", `/series/${encodeURIComponent(TAWHID.slug)}`);
});

test("latest mixes lessons and standalone items, newest first", async ({ page }) => {
  await page.goto("/");
  const latest = page.locator("section", { has: page.getByRole("heading", { name: "آخر الدروس" }) }).getByRole("link");
  await expect(latest).toHaveCount(5);
  await expect(latest.first()).toContainText("باب فضل التوحيد");
  await expect(latest.first()).toHaveAttribute("href", `/series/${encodeURIComponent(TAWHID.slug)}/24`);
  await expect(latest.nth(3)).toContainText("قسوة القلب وعلاجها");
  await expect(latest.nth(3)).toContainText("موعظة");
  await expect(latest.nth(3)).toHaveAttribute("href", `/lectures/${encodeURIComponent("قسوة-القلب-وعلاجها")}`);
});

for (const [width, count] of [[390, 2], [1440, 3]] as const) {
  test(`at ${width}px it shows ${count} of the ongoing series, and no completed one`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    const ongoing = page.locator("section", { has: page.getByRole("heading", { name: "السلاسل الجارية" }) }).getByRole("listitem");
    await expect(ongoing.filter({ visible: true })).toHaveCount(count);
    await expect(ongoing.filter({ hasText: NAWAWI.title })).toHaveCount(0);
  });
}
