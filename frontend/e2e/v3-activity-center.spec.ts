import AxeBuilder from "@axe-core/playwright";
import { expect, request as playwrightRequest, test, type Browser } from "@playwright/test";
import { installIssuedSession, issuedSessionCookieHeader, issueRotatingSession } from "./rotating-students";
import { frontendOrigin } from "../src/lib/api/e2e-ports";

/**
 * D-119 Activity Center — an Admin reads an Instructor's change as a sentence about a Course.
 *
 * A real Instructor creates and reprices their own draft Course through the API. The Admin's Activity Center
 * then names the Course (not its identifier), shows the price before and after, narrows the list to
 * that Course from the row itself, and clears the narrowing again — in English and in Arabic.
 */

const ADMIN = { email: "admin@example.test", accountID: "a0000000-0000-0000-0000-000000000000" };
const INSTRUCTOR = { email: "instructor@example.test", accountID: "a0000000-0000-0000-0000-000000000003" };
const INSTITUTION = "91000000-0000-0000-0000-000000000001";
// A course of its own, so no other suite's fixture (or its publication) shapes what this one reads.
const RUN = Date.now();
const DRAFT_TITLE = `Activity Center Course ${RUN}`;
const DRAFT_TITLE_AR = `مقرر سجل النشاط ${RUN}`;

async function instructorAPI() {
  const session = issueRotatingSession(INSTRUCTOR);
  return playwrightRequest.newContext({
    baseURL: frontendOrigin(),
    extraHTTPHeaders: {
      Accept: "application/json, application/problem+json",
      Origin: frontendOrigin(),
      Cookie: issuedSessionCookieHeader(session),
      "X-CSRF-Token": session.csrf_token,
    },
  });
}

async function createPricedCourse(): Promise<string> {
  const api = await instructorAPI();
  const created = await api.post("/api/v1/courses", {
    data: { title_ar: DRAFT_TITLE_AR, title_en: DRAFT_TITLE, description_ar: "وصف", description_en: "Desc", institution_id: INSTITUTION },
  });
  expect(created.status(), await created.text()).toBe(201);
  const courseID = ((await created.json()) as { id: string }).id;
  for (const fils of [15000, 12000]) {
    const priced = await api.put(`/api/v1/courses/${courseID}/price`, { data: { price_minor_units: fils, reason: "" } });
    expect(priced.status(), await priced.text()).toBe(200);
  }
  await api.dispose();
  return courseID;
}

async function adminPage(browser: Browser, locale: "ar" | "en") {
  const context = await browser.newContext({ locale: locale === "ar" ? "ar-EG" : "en-US", viewport: { width: 1440, height: 900 } });
  await installIssuedSession(context, issueRotatingSession(ADMIN));
  const page = await context.newPage();
  await page.goto(`/${locale}/admin/audit`);
  return { context, page };
}

test.describe("D-119 Activity Center: course names, changes and the course filter", () => {
  test("an Instructor's price change reads as a change to a named Course, and narrows to it", async ({ browser }) => {
    const courseID = await createPricedCourse();

    const { context, page } = await adminPage(browser, "en");
    const table = page.locator("table");
    const row = table.locator("tbody tr").filter({ hasText: "Price:" }).filter({ hasText: DRAFT_TITLE }).first();
    await expect(row).toBeVisible();
    await expect(row.getByTestId("admin-audit-changes")).toContainText("15.000 KWD");
    await expect(row.getByTestId("admin-audit-changes")).toContainText("12.000 KWD");
    // The Course is named, never shown as its identifier.
    await expect(row).not.toContainText(courseID);
    const results = await new AxeBuilder({ page }).include("table").withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
    expect(results.violations.map((violation) => violation.id)).toEqual([]);

    // The Course in the row narrows the whole list to that Course.
    await row.getByRole("button", { name: `Show activity for ${DRAFT_TITLE}` }).click();
    const chip = page.getByTestId("admin-audit-course-filter");
    await expect(chip).toContainText(`Course: ${DRAFT_TITLE}`);
    await expect(table.locator("tbody tr").first()).toBeVisible();
    const courses = await table.getByTestId("admin-audit-course").allInnerTexts();
    expect(courses.length).toBeGreaterThan(0);
    expect(new Set(courses)).toEqual(new Set([DRAFT_TITLE]));
    await chip.getByRole("button", { name: "Show every course" }).click();
    await expect(chip).toHaveCount(0);
    await context.close();

    const arabic = await adminPage(browser, "ar");
    const arRow = arabic.page.locator("table tbody tr").filter({ hasText: "السعر:" }).filter({ hasText: DRAFT_TITLE_AR }).first();
    await expect(arRow.getByTestId("admin-audit-changes")).toContainText("12.000 د.ك");
    await expect(arRow.getByRole("button", { name: `عرض نشاط ${DRAFT_TITLE_AR}` })).toBeVisible();
    await arabic.context.close();
  });
});
