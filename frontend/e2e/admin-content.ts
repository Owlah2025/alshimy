import path from "path";
import { expect, type Locator, type Page } from "@playwright/test";

/** Shared steps of the admin content suites (spec 002). They act as an admin does, on the screen. */

export const fixture = (name: string) => path.join(__dirname, "fixtures", name);

/** Creates a series on its form and leaves the page on its editor. */
export async function createSeries(page: Page, title: string, category = "فقه"): Promise<void> {
  await page.goto("/admin/series/new");
  await page.getByLabel("اسم السلسلة").fill(title);
  await page.getByLabel("العلم").selectOption({ label: category });
  await page.getByRole("button", { name: "إنشاء السلسلة" }).click();
  await expect(page).toHaveURL(/\/admin\/series\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
}

export function lessonPanel(page: Page): Locator {
  return page.getByTestId("lesson-panel");
}

export async function saveLesson(page: Page): Promise<void> {
  await lessonPanel(page).getByRole("button", { name: "حفظ الدرس" }).click();
}

/** Adds a lesson as a draft and leaves it open in the panel. */
export async function addLesson(page: Page, title: string): Promise<void> {
  await page.getByRole("button", { name: "إضافة درس" }).click();
  const panel = lessonPanel(page);
  await expect(panel.getByRole("heading", { name: "درس جديد" })).toBeFocused();
  await panel.getByLabel("العنوان", { exact: true }).fill(title);
  await saveLesson(page);
  await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");
}

/** Chooses a file in an upload field and waits until the server has checked and published it. */
export async function uploadInto(field: Locator, file: string): Promise<void> {
  await field.locator('input[type="file"]').setInputFiles(fixture(file));
  await expect(field.getByTestId("upload-status")).toHaveAttribute("data-phase", "ready", { timeout: 30_000 });
}

export function lessonRow(page: Page, title: string): Locator {
  return page.getByTestId("lessons-table").getByRole("row").filter({ hasText: title });
}
