import { signedInAdmin } from "./admin-api";
import { JAR, QASWA } from "./pages";
import { expect, test } from "./test";

/** US5 — standalone items and the علوم (FR-010, FR-011, FR-014; Series artboard, second tab). */
test.use({ viewport: { width: 390, height: 844 } });

test("a type is chosen, an item opens and plays, and back keeps the filter", async ({ page }) => {
  await page.goto("/series");
  await page.getByRole("link", { name: "محاضرات متفرقة" }).click();
  const rows = page.getByRole("main").getByRole("listitem").filter({ hasText: /\d د$/ });
  await expect(rows).toHaveCount(5);
  await expect(rows.first()).toContainText(QASWA.title);

  await page.getByRole("link", { name: "خطبة", exact: true }).click();
  await expect(page).toHaveURL(/type=sermon/);
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toContainText("خطبة: فضل العشر الأوائل");
  await expect(rows.first()).toContainText("صوت فقط");

  await rows.first().getByRole("link").click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("خطبة: فضل العشر الأوائل");
  // It has a sound alone, so its player is there at once.
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => page.getByTestId("audio").evaluate((audio: HTMLAudioElement) => audio.currentTime)).toBeGreaterThan(0.5);

  await page.goBack();
  await expect(page).toHaveURL(/type=sermon/);
  await expect(page.getByRole("link", { name: "خطبة", exact: true })).toHaveAttribute("aria-current", "true");
  await expect(rows).toHaveCount(2);
});

test("both filters work together, and a choice with nothing says so", async ({ page }) => {
  await page.goto("/lectures");
  await page.getByRole("link", { name: "رقائق", exact: true }).click();
  await page.getByRole("link", { name: "محاضرة", exact: true }).click();
  await expect(page).toHaveURL(/type=lecture&category=/);
  await expect(page.getByRole("link", { name: /كيف تطلب العلم/ })).toBeVisible();
  await page.getByRole("link", { name: "خطبة", exact: true }).click();
  await expect(page.getByRole("heading", { name: "مفيش محاضرات بالاختيار ده" })).toBeVisible();
  await page.getByRole("link", { name: "كل المحاضرات" }).click();
  await expect(page).toHaveURL(/\/lectures$/);
});

test("a standalone item is a lesson's page without the parts of a series", async ({ page }) => {
  await page.goto(`/lectures/${QASWA.slug}`);
  await expect(page.getByTestId("back-header")).toContainText("موعظة");
  await expect(page.getByRole("tab", { name: "فيديو" })).toBeVisible();
  await expect(page.getByRole("link", { name: "تحميل MP3" })).toBeVisible();
  await expect(page.getByText(/الدرس \d/)).toHaveCount(0);
  await expect(page.getByRole("link", { name: /الدرس التالي|الدرس السابق/ })).toHaveCount(0);
  await page.getByRole("link", { name: "رجوع للمحاضرات" }).click();
  await expect(page).toHaveURL(/\/lectures$/);
});

test("a علم opens from the front page with its series and its standalone items", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("main").getByRole("link", { name: /^رقائق/ }).last().click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("رقائق");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 2 })).toHaveText(["السلاسل العلمية", "محاضرات متفرقة"]);
  await expect(main.getByRole("heading", { level: 3 })).toHaveText(["شرح رياض الصالحين"]);
  await expect(main.getByRole("listitem")).toHaveCount(3);
});

test("a hidden standalone item leaves its page, the lists and its علم on the next load", async ({ page }) => {
  const admin = await signedInAdmin();
  const record = `/items/${JAR.id}`;
  const named = page.getByRole("link", { name: new RegExp(JAR.title) });
  try {
    await page.goto("/category/حديث");
    await expect(named).toBeVisible();
    await admin.change("POST", record, "/state", { state: "hidden" });
    expect((await page.goto(`/lectures/${JAR.slug}`))?.status()).toBe(404);
    for (const address of ["/lectures", "/category/حديث"]) {
      expect((await page.goto(address))?.status()).toBe(200);
      await expect(named).toHaveCount(0);
    }
  } finally {
    await admin.change("POST", record, "/state", { state: "published" });
    await admin.close();
  }
  expect((await page.goto(`/lectures/${JAR.slug}`))?.status()).toBe(200);
});
