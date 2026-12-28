import type { Page } from "@playwright/test";
import { signedInAdmin } from "./admin-api";
import { NAWAWI, SHUJA, TAWHID } from "./pages";
import { expect, test } from "./test";

/** US6, before an attempt — the exam on the page of its series, the list, and the rules (FR-022 to FR-024, D11). */

const FACTS = "7 أسئلة (منها 2 مقالي) · 20 دقيقة · النجاح 60% · 3 محاولات";
/** A series that goes on, with a published exam. */
const RIYAD = { slug: "شرح-رياض-الصالحين", title: "شرح رياض الصالحين" };
/** A series whose exam an admin closed. */
const JUZ_AMMA = { slug: "تفسير-جزء-عم" };
const WAITS = "الاختبار متاح بعد اكتمال السلسلة";

const card = (page: Page) => page.getByTestId("exam-card");

test("a visitor goes from the series to the rules, and leaves for an account that leads back", async ({ page }) => {
  await page.goto(`/series/${NAWAWI.slug}`);
  await expect(card(page)).toHaveCount(1);
  await expect(card(page).getByRole("heading", { name: "اختبار السلسلة متاح" })).toBeVisible();
  await expect(card(page)).toContainText(FACTS);
  await expect(card(page)).toContainText("اختياري. طلب الإجازة هيفتح قريب، ونتيجتك محفوظة.");
  await card(page).getByRole("link", { name: "ادخل الاختبار" }).click();

  await expect(page).toHaveURL(`/exams/${encodeURIComponent(NAWAWI.slug)}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(NAWAWI.title);
  await expect(page).toHaveTitle(new RegExp(`^اختبار ${NAWAWI.title}`));
  await expect(page.locator('meta[name="description"]')).toHaveAttribute("content", FACTS);
  const rules = page.locator("dl[aria-label='قواعد الاختبار']");
  for (const [name, value] of [["الأسئلة", "7"], ["المدة", "20 دقيقة"], ["النجاح من", "60%"], ["المحاولات", "3"]]) {
    await expect(rules.locator("div").filter({ hasText: name })).toHaveText(`${name}${value}`);
  }
  await expect(page.getByText("فيه 5 أسئلة اختيار وسؤالين مقاليين.")).toBeVisible();
  await expect(page.getByRole("button", { name: "ابدأ الاختبار" })).toHaveCount(0);

  const entry = page.getByRole("region", { name: "ادخل بحسابك عشان تبدأ" });
  const back = new RegExp(`returnTo=${encodeURIComponent(`/exams/${encodeURIComponent(NAWAWI.slug)}`).replaceAll("%", "%")}`);
  await expect(entry.getByRole("link", { name: "حساب جديد" })).toHaveAttribute("href", back);
  await expect(entry.getByRole("link", { name: "تسجيل الدخول" })).toHaveAttribute("href", back);
});

test("the list has the open exams, the newest first", async ({ page }) => {
  await page.goto("/exams");
  await expect(card(page).getByRole("heading")).toHaveText([NAWAWI.title, SHUJA.title]);
  await expect(card(page).last()).toContainText("4 أسئلة · 10 دقائق · النجاح 70% · محاولتين");
  await expect(card(page).last()).toContainText("اختياري. الشهادات هتفتح قريب، ونتيجتك محفوظة.");
  await page.getByRole("link", { name: `ادخل اختبار ${SHUJA.title}` }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(SHUJA.title);
  await expect(page.getByText("بيتصحح على طول، والنتيجة بتظهر أول ما تسلّم.")).toBeVisible();
  await expect(page.getByText("المقالي")).toHaveCount(0);
});

for (const viewport of [{ width: 390, height: 844 }, { width: 1440, height: 900 }]) {
  test(`a lesson has the card too, at ${viewport.width}px`, async ({ page }) => {
    await page.setViewportSize(viewport);
    await page.goto(`/series/${NAWAWI.slug}/3`);
    await expect(card(page)).toHaveCount(1);
    await expect(card(page).getByRole("link", { name: "ادخل الاختبار" })).toBeVisible();
  });
}

test("while a series goes on its exam cannot be entered", async ({ page, request }) => {
  await page.goto(`/series/${RIYAD.slug}`);
  await expect(card(page)).toContainText(WAITS);
  await expect(card(page).getByRole("link")).toHaveCount(0);
  await page.goto(`/exams/${RIYAD.slug}`);
  await expect(page.getByText(WAITS)).toBeVisible();
  await expect(page.getByTestId("exam-sign-in")).toHaveCount(0);
  expect(await (await request.get("/sitemap.xml")).text()).not.toContain(`/exams/${encodeURIComponent(RIYAD.slug)}`);
});

test("an exam in work and a closed one are unknown addresses, and their series have no card", async ({ page }) => {
  for (const slug of [TAWHID.slug, JUZ_AMMA.slug]) {
    expect((await page.goto(`/exams/${slug}`))?.status(), slug).toBe(404);
    await page.goto(`/series/${slug}`);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(card(page), slug).toHaveCount(0);
  }
});

test("a series that goes on again closes its exam on the next load, and opens it after that", async ({ page, request }) => {
  const listed = async () => (await (await request.get("/sitemap.xml")).text()).includes(`/exams/${encodeURIComponent(SHUJA.slug)}</loc>`);
  const admin = await signedInAdmin();
  try {
    expect(await listed()).toBe(true);
    await admin.change("PATCH", `/series/${SHUJA.id}`, "", { status: "ongoing" });
    await page.goto(`/series/${SHUJA.slug}`);
    await expect(card(page)).toContainText(WAITS);
    await page.goto("/exams");
    await expect(card(page).getByRole("heading")).toHaveText([NAWAWI.title]);
    expect(await listed()).toBe(false);
  } finally {
    await admin.change("PATCH", `/series/${SHUJA.id}`, "", { status: "completed" });
    await admin.close();
  }
  await page.goto(`/series/${SHUJA.slug}`);
  await expect(card(page).getByRole("link", { name: "ادخل الاختبار" })).toBeVisible();
});

test("without an open exam the list says so", async ({ page }) => {
  const admin = await signedInAdmin();
  const exams = await Promise.all([NAWAWI.id, SHUJA.id].map(async (series) => (await admin.send("GET", `/series/${series}/exam`)) as { id: string; version: number }));
  try {
    for (const exam of exams) exam.version = ((await admin.send("POST", `/exams/${exam.id}/close`, undefined, exam.version)) as { version: number }).version;
    await page.goto("/exams");
    await expect(page.getByRole("heading", { name: "لسه مفيش اختبارات مفتوحة" })).toBeVisible();
    await expect(card(page)).toHaveCount(0);
    await page.getByRole("link", { name: "كل السلاسل" }).click();
    await expect(page).toHaveURL("/series");
  } finally {
    // The last one becomes the newest, as before.
    for (const exam of exams.reverse()) await admin.send("POST", `/exams/${exam.id}/publish`, {}, exam.version);
    await admin.close();
  }
  await page.goto("/exams");
  await expect(card(page).getByRole("heading")).toHaveText([NAWAWI.title, SHUJA.title]);
});
