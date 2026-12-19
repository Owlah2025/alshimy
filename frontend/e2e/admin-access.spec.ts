import { expect, test } from "@playwright/test";
import { ADMIN, STUDENT } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/**
 * US2 — who reaches the admin area (`contracts/ui-routes.md`). The server decides: the admin layout
 * asks `GET /api/v1/admin/ping` with the visitor's cookies before it renders anything.
 */

const sections: [string, string][] = [
  ["/admin", "الرئيسية"],
  ["/admin/series", "السلاسل والدروس"],
  ["/admin/import", "استيراد من يوتيوب"],
  ["/admin/questions", "الأسئلة"],
  ["/admin/ijazah", "طلبات الإجازة"],
  ["/admin/exams", "الاختبارات"],
  ["/admin/grading", "تصحيح المقالي"],
  ["/admin/templates", "قوالب الشهادة والإجازة"],
  ["/admin/live", "البث والإعلانات"],
  ["/admin/settings", "الإعدادات"],
];

test("a signed-out visitor is sent to sign in and carries the page they asked for", async ({ page }) => {
  await page.goto("/admin/settings");
  await expect(page).toHaveURL(/\/auth\/login\?returnTo=%2Fadmin%2Fsettings$/);
  await expect(page.getByTestId("admin-sidebar")).toHaveCount(0);
});

test("a student sees the not-allowed page and none of the admin area", async ({ context }) => {
  const page = await signInWithSeededSession(context, STUDENT);
  await page.goto("/admin");
  await expect(page).toHaveURL(/\/not-allowed$/);
  await expect(page.getByTestId("not-allowed")).toBeVisible();
  await expect(page.getByTestId("admin-sidebar")).toHaveCount(0);
  await expect(page.getByTestId("site-footer")).toBeVisible();
});

test("an admin gets the sidebar, and every section lands on its coming-soon page with that item active", async ({
  context,
}) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/admin");
  const sidebar = page.getByTestId("admin-sidebar");
  await expect(sidebar).toBeVisible();
  await expect(sidebar.locator('[aria-current="page"]')).toHaveText("الرئيسية");
  await expect(sidebar.getByRole("link")).toHaveCount(sections.length + 1);

  for (const [path, label] of sections) {
    await sidebar.getByRole("link", { name: label, exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`${path}$`));
    await expect(page.getByTestId("coming-soon")).toBeVisible();
    await expect(page.getByTestId("admin-sidebar").locator('[aria-current="page"]')).toHaveText(label);
  }

  await sidebar.getByRole("link", { name: "عرض الموقع" }).click();
  await expect(page).toHaveURL(/\/$/);
});
