import type { Page } from "@playwright/test";
import { NAWAWI } from "./pages";
import { expect, test } from "./test";

/** US2 — sharing (FR-035, D7). What is shared is the page's one address, without the visitor's filters. */
const title = "الحديث الثالث: بني الإسلام على خمس";
const lesson = `/series/${NAWAWI.slug}/3`;

async function canonical(page: Page): Promise<string> {
  return (await page.locator('link[rel="canonical"]').getAttribute("href"))!;
}

test("a device with a share sheet gets the title and the address", async ({ page }) => {
  await page.addInitScript(() => {
    const shared: unknown[] = [];
    Object.assign(window, { shared });
    Object.defineProperty(navigator, "share", { value: async (data: unknown) => void shared.push(data) });
  });
  await page.goto(`${lesson}?from=somewhere`);
  await page.getByRole("button", { name: "مشاركة", exact: true }).click();
  const url = await canonical(page);
  expect(url.endsWith(encodeURI(lesson))).toBe(true);
  await expect.poll(() => page.evaluate(() => (window as unknown as { shared: unknown[] }).shared)).toEqual([{ title, url }]);
  await expect(page.getByTestId("share-menu")).toHaveCount(0);

  await page.goto(`/series/${NAWAWI.slug}?order=newest`);
  await page.getByRole("button", { name: "مشاركة السلسلة" }).click();
  expect(await page.evaluate(() => (window as unknown as { shared: { url: string }[] }).shared[0].url)).toBe(await canonical(page));
  expect(await canonical(page)).not.toContain("order");
});

test.describe("without a share sheet", () => {
  test.beforeEach(async ({ page, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await page.addInitScript(() => Object.defineProperty(navigator, "share", { value: undefined }));
    await page.goto(lesson);
  });

  test("the address is copied, and WhatsApp and Telegram get it", async ({ page }) => {
    const url = await canonical(page);
    await page.getByRole("button", { name: "مشاركة", exact: true }).click();
    const menu = page.getByTestId("share-menu");
    await menu.getByRole("button", { name: "نسخ الرابط" }).click();
    await expect(menu.getByRole("status")).toHaveText("اتنسخ الرابط");
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(url);

    const whatsapp = new URL((await menu.getByRole("link", { name: "واتساب" }).getAttribute("href"))!);
    expect([whatsapp.origin, whatsapp.searchParams.get("text")]).toEqual(["https://wa.me", `${title}\n${url}`]);
    const telegram = new URL((await menu.getByRole("link", { name: "تليجرام" }).getAttribute("href"))!);
    expect([telegram.origin, telegram.searchParams.get("url"), telegram.searchParams.get("text")]).toEqual(["https://t.me", url, title]);
  });

  test("a clipboard that refuses shows the address to copy by hand", async ({ page }) => {
    await page.evaluate(() => Object.defineProperty(navigator, "clipboard", { value: undefined }));
    await page.getByRole("button", { name: "مشاركة", exact: true }).click();
    const menu = page.getByTestId("share-menu");
    await menu.getByRole("button", { name: "نسخ الرابط" }).click();
    await expect(menu.getByRole("textbox")).toHaveValue(await canonical(page));
  });

  test("the menu works with the keyboard, and Escape closes it", async ({ page }) => {
    const button = page.getByRole("button", { name: "مشاركة", exact: true });
    await button.focus();
    await page.keyboard.press("Enter");
    const menu = page.getByTestId("share-menu");
    await expect(menu).toBeVisible();
    expect(await menu.evaluate((node) => node.contains(document.activeElement)), "the focus is in the menu").toBe(true);
    await page.keyboard.press("Escape");
    await expect(menu).toHaveCount(0);
    await expect(button).toBeFocused();
  });
});
