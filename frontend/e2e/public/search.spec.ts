import type { Page } from "@playwright/test";
import { SHUJA } from "./pages";
import { expect, test } from "./test";

/** US6 — search that understands Arabic spelling (FR-025, FR-026, FR-027; Search artboard). */
test.use({ viewport: { width: 390, height: 844 } });

const LESSON = "باب صفة الصلاة";
const field = (page: Page) => page.getByRole("searchbox", { name: "البحث" });
const group = (page: Page, title: string) =>
  page.getByRole("main").locator("section").filter({ has: page.getByRole("heading", { level: 2, name: title }) });

test("every spelling finds the lesson, and its series says how many of its lessons match", async ({ page }) => {
  await page.goto("/search");
  for (const spelling of ["الصلاه", "صلاة", "الصَّلاة", "صفه الصلاة"]) {
    await field(page).fill(spelling);
    await expect(page).toHaveURL((url) => url.searchParams.get("q") === spelling);
    await expect(group(page, "السلاسل").getByRole("link")).toContainText(` عن ${spelling}`);
    await expect(group(page, "الدروس").getByRole("link", { name: LESSON })).toContainText(`${SHUJA.title} · الدرس 11`);
  }
  await field(page).fill("الصلاة");
  await expect(page.getByRole("heading", { level: 2, name: "السلاسل (1)" })).toBeVisible();
  await expect(group(page, "السلاسل").getByRole("link")).toContainText("فقه · 36 درسًا · فيها 9 دروس عن الصلاة");
  await expect(page.getByRole("heading", { level: 2, name: "الدروس (9)" })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "سؤال وجواب (1)" })).toBeVisible();
  await expect(group(page, "سؤال وجواب").getByRole("link")).toContainText("سؤال تجريبي عن قصر الصلاة في السفر القصيرفقه · رد صوتي");
  await expect(page.getByRole("main").getByRole("status")).toHaveText("لقينا 11 نتيجة");
});

test("a result opens, and back finds the same list", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "البحث" }).first().click();
  await field(page).fill("صفه الصلاه");
  await field(page).press("Enter");
  await group(page, "الدروس").getByRole("link", { name: LESSON }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(LESSON);
  await page.goBack();
  await expect(field(page)).toHaveValue("صفه الصلاه");
  await expect(group(page, "الدروس").getByRole("link", { name: LESSON })).toBeVisible();

  // The menu's link to the search is an empty one, also from a search.
  await page.getByTestId("bottom-nav").getByRole("link", { name: "بحث" }).click();
  await expect(field(page)).toHaveValue("");
  await expect(page.getByRole("main").getByRole("link")).toHaveCount(0);
});

test("a search is shared by its address, and nothing in it hints at a secret record", async ({ page }) => {
  const answers: string[] = [];
  // Read on the way: the browser does not always hand over the text of an answer that the page has used.
  await page.route("**/api/v1/search?*", async (route) => {
    const response = await route.fetch();
    answers.push(await response.text());
    await route.fulfill({ response });
  });
  for (const query of ["الصلاة", "SECRET", "secret الصلاة"]) {
    await page.goto(`/search?q=${encodeURIComponent(query)}`);
    await expect(field(page)).toHaveValue(query);
    if (query === "الصلاة") await expect(group(page, "الدروس").getByRole("link")).toHaveCount(9);
    else await expect(page.getByRole("heading", { level: 2 })).toHaveText(`مفيش نتايج لكلمة «${query}»`);
  }
  expect(answers).toHaveLength(3);
  expect(answers[0]).not.toContain("SECRET");
  for (const answer of answers.slice(1)) {
    expect(JSON.parse(answer)).toMatchObject({ series: { total: 0, data: [] }, lessons: { total: 0, data: [] }, questions: { total: 0, data: [] } });
  }
});

test("nothing found says so and offers the series", async ({ page }) => {
  await page.goto("/search?q=زلزال");
  await expect(page.getByRole("heading", { level: 2, name: "مفيش نتايج لكلمة «زلزال»" })).toBeVisible();
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
  await page.getByRole("link", { name: "كل السلاسل" }).click();
  await expect(page).toHaveURL(/\/series$/);
});

test("over the limit, and without an answer, the page says so and tries again", async ({ page }) => {
  await page.route("**/api/v1/search?*", (route) => route.fulfill({ status: 429, headers: { "Retry-After": "60" }, json: { code: "RATE_LIMITED" } }));
  await page.goto("/search?q=الصلاة");
  const error = page.getByTestId("search-error");
  await expect(error).toContainText("بحثت كتير في وقت قصير");
  await expect(error).toContainText("استنى دقيقة وحاول تاني.");

  await page.unroute("**/api/v1/search?*");
  await page.route("**/api/v1/search?*", (route) => route.abort());
  await error.getByRole("button", { name: "حاول تاني" }).click();
  await expect(error).toContainText("مقدرناش نبحث دلوقتي");

  await page.unroute("**/api/v1/search?*");
  await error.getByRole("button", { name: "حاول تاني" }).click();
  await expect(group(page, "الدروس").getByRole("link")).toHaveCount(9);
  await expect(error).toHaveCount(0);
});
