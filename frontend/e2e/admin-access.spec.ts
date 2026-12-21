import { expect, test } from "@playwright/test";
import { ADMIN, STUDENT } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/** Built by spec 002; every other section is still its coming-soon page. */
const built = new Set(["/admin/series", "/admin/settings"]);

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

// SC-007: every admin section, not only one, refuses a signed-out visitor and a student.
for (const [path] of sections) {
  test(`a signed-out visitor on ${path} is sent to sign in and carries the page they asked for`, async ({
    page,
  }) => {
    await page.goto(path);
    await expect(page).toHaveURL(new RegExp(`/auth/login\\?returnTo=${encodeURIComponent(path)}$`));
    await expect(page.getByTestId("admin-sidebar")).toHaveCount(0);
  });
}

// Each refused student page costs about four session lookups (the ping, the password-change
// question, and the page's own session check), and the API allows 60 session lookups a minute from
// one address (`DevelopmentSessionPolicy`). The whole e2e run comes from one address, so these ten
// checks are paced to stay inside that limit rather than raise it.
const STUDENT_CHECK_PACE_MS = 5_000;

for (const [path] of sections) {
  test(`a student on ${path} sees the not-allowed page and none of the admin area`, async ({ context }) => {
    const page = await signInWithSeededSession(context, STUDENT);
    await page.waitForTimeout(STUDENT_CHECK_PACE_MS);
    await page.goto(path);
    await expect(page).toHaveURL(/\/not-allowed$/);
    await expect(page.getByTestId("not-allowed")).toBeVisible();
    await expect(page.getByTestId("admin-sidebar")).toHaveCount(0);
    await expect(page.getByTestId("site-footer")).toBeVisible();
  });
}

test("an admin gets the sidebar, and every section opens with that item active", async ({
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
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByTestId("coming-soon")).toHaveCount(built.has(path) ? 0 : 1);
    await expect(page.getByTestId("admin-sidebar").locator('[aria-current="page"]')).toHaveText(label);
  }

  await sidebar.getByRole("link", { name: "عرض الموقع" }).click();
  await expect(page).toHaveURL(/\/$/);
});
