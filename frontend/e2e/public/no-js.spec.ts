import { signedInAdmin } from "./admin-api";
import { lessonID, NAWAWI, PUBLIC_PAGES, SHUJA } from "./pages";
import { expect, test } from "./test";

/**
 * US2 — the site is read without JavaScript (FR-033, `contracts/ui-routes.md`): only the small player,
 * the remembered places and marks, the share button and the search itself need it.
 */
test.use({ javaScriptEnabled: false });

for (const { path: address, title } of PUBLIC_PAGES) {
  test(`${address} can be read`, async ({ page }) => {
    const response = await page.goto(address);
    expect(response?.status()).toBe(200);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
    await expect(page.getByRole("contentinfo")).toBeVisible();
  });
}

test("the links lead from the list to a lesson, whose sound has the browser's own control", async ({ page }) => {
  await page.goto("/series");
  await page.getByRole("link", { name: "حديث", exact: true }).click();
  await page.getByRole("link", { name: new RegExp(NAWAWI.title) }).click();
  await page.getByRole("link", { name: "الأحدث أولًا" }).click();
  await page.getByRole("link", { name: "الأقدم أولًا" }).click();
  await page.getByRole("link", { name: /الحديث الثالث/ }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("الحديث الثالث: بني الإسلام على خمس");

  const control = page.locator("audio[controls]");
  await expect(control).toBeVisible();
  await expect(control).toHaveAttribute("src", /\.mp3$/);
  await expect(page.getByRole("link", { name: "افتح على يوتيوب" })).toBeVisible();
  // What would do nothing is not shown.
  await expect(page.getByRole("tab")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "شغّل الفيديو" })).toBeHidden();
  await expect(page.getByRole("button", { name: "مشاركة" })).toBeHidden();

  await page.getByRole("link", { name: /الدرس التالي/ }).click();
  await page.getByRole("link", { name: /الدرس التالي/ }).click();
  await expect(page.locator("audio[controls]"), "a lesson with a sound alone").toBeVisible();
});

// Its protection and its human check need a script (006), so there is no form that would do nothing.
test("the form of «اسأل الشيخ» says what it needs", async ({ page }) => {
  await page.goto("/ask");
  await expect(page.locator("noscript p")).toHaveText("الفورم محتاج جافاسكريبت شغّال في المتصفح.");
  await expect(page.locator("noscript p")).toBeVisible();
  await expect(page.getByTestId("ask-form")).toBeHidden();
});

test("an address that no page has says so", async ({ page }) => {
  expect((await page.goto("/not-a-page"))?.status()).toBe(404);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("هذه الصفحة غير موجودة");
  await expect(page.getByRole("contentinfo")).toBeVisible();
});

// The known limit of research R4: the status is right, and the page is empty without JavaScript.
test("a hidden lesson answers 404", async ({ request }) => {
  const admin = await signedInAdmin();
  const record = `/items/${lessonID(4, 3)}`;
  try {
    await admin.change("POST", record, "/state", { state: "hidden" });
    expect((await request.get(`/series/${SHUJA.slug}/3`)).status()).toBe(404);
  } finally {
    await admin.change("POST", record, "/state", { state: "published" });
    await admin.close();
  }
});
