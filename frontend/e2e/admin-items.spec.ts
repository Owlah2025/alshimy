import { expect, test } from "@playwright/test";
import { lessonPanel, uploadInto } from "./admin-content";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/** US4 — standalone lectures, sermons and admonitions (T040; quickstart §5). */

test("an admin adds a type, creates one item of each type with audio, and filters by type", async ({ context }) => {
  test.setTimeout(120_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 1440, height: 900 });

  await page.goto("/admin/series?tab=taxonomy");
  const types = page.getByTestId("terms-item-types");
  await types.getByLabel("اسم النوع").fill("درس عام");
  await types.getByRole("button", { name: "إضافة نوع" }).click();
  await expect(types.getByRole("listitem")).toHaveCount(4);
  await types.getByRole("button", { name: "تعديل اسم درس عام" }).click();
  await types.getByLabel("تعديل اسم درس عام").fill("كلمة");
  await types.getByLabel("تعديل اسم درس عام").press("Enter");
  await types.getByRole("button", { name: "قدّم كلمة" }).click();
  await expect(types.getByRole("listitem").nth(2)).toContainText("كلمة");

  for (const type of ["محاضرة", "موعظة", "خطبة", "كلمة"]) {
    await test.step(type, async () => {
      await page.goto("/admin/items/new");
      const panel = lessonPanel(page);
      await panel.getByLabel("العنوان", { exact: true }).fill(`مادة ${type}`);
      await panel.getByLabel("النوع").selectOption({ label: type });
      await panel.getByLabel("العلم").selectOption({ label: "فقه" });
      await uploadInto(panel.getByTestId("lesson-audio"), "silent-3s.mp3");
      await panel.getByLabel("النشر").selectOption("published");
      await panel.getByRole("button", { name: "حفظ المادة" }).click();
      await expect(panel.getByTestId("notice")).toHaveText("اتحفظت المادة.");
      await expect(page).toHaveURL(/\/admin\/items\/[0-9a-f-]{36}$/);
    });
  }

  await page.goto("/admin/series?tab=items");
  await expect(page.getByTestId("admin-sidebar").locator('[aria-current="page"]')).toHaveText("السلاسل والدروس");
  const rows = page.getByTestId("items-table").locator("tbody").getByRole("row");
  await expect(rows.filter({ hasText: "مادة " })).toHaveCount(4);
  // Newest first: the seeded item is older than today's.
  await expect(rows.last()).toContainText("[عنوان الخطبة]");
  await page.getByRole("search").getByLabel("النوع").selectOption({ label: "كلمة" });
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("مادة كلمة");
  await expect(page).toHaveURL(/type=/);

  await page.goto("/admin/series?tab=taxonomy");
  await page.getByRole("button", { name: "حذف كلمة" }).click();
  await page.getByRole("button", { name: "حذف", exact: true }).click();
  await expect(page.getByRole("dialog").or(page.getByRole("alertdialog"))).toContainText("مينفعش يتشال: مستخدم في 1.");
});

test("an item without a type and a علم is refused on those fields", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await page.goto("/admin/items/new");
  const panel = lessonPanel(page);
  await panel.getByLabel("العنوان", { exact: true }).fill("مادة ناقصة");
  // The server names one field at a time, in the order of the form.
  for (const [field, choice] of [
    ["النوع", "خطبة"],
    ["العلم", "فقه"],
  ]) {
    await panel.getByRole("button", { name: "حفظ المادة" }).click();
    await expect(panel.getByLabel(field)).toHaveAttribute("aria-invalid", "true");
    await expect(panel.getByLabel(field)).toHaveAccessibleDescription("مطلوب.");
    await panel.getByLabel(field).selectOption({ label: choice });
  }
  await panel.getByRole("button", { name: "حفظ المادة" }).click();
  await expect(panel.getByTestId("notice")).toHaveText("اتحفظت المادة.");
});
