import AxeBuilder from "@axe-core/playwright";
import { expect, request as playwrightRequest, test, type Browser } from "@playwright/test";
import { installIssuedSession, issuedSessionCookieHeader, issueRotatingSession } from "./rotating-students";
import { frontendOrigin } from "../src/lib/api/e2e-ports";

/**
 * D-119 items 4 and 13 — My Learning says what the Student owns of each Course.
 *
 * Read from the running product: a Student who owns one of CS101's two Sections sees "1 of 2
 * sections" and where the rest is; a Course-wide Student sees "Full course" and no count; Arabic
 * writes the same counts in Western digits. The card is a statement the API makes, so the test also
 * checks the dashboard payload the page was rendered from.
 */

const SECTION_OWNER = { email: "v3-section-owner@example.test", accountID: "08b80000-0000-0000-0000-000000000001" };
const COURSE_WIDE = { email: "student-active@example.test", accountID: "a0000000-0000-0000-0000-000000000001" };
const CS101 = "CS101: Introduction to Programming";
const CS101_ID = "c0000000-0000-0000-0000-000000000001";
const CS101_SLUG = "course-c0000000000000000000000000000001";
const OWNED_LESSON_ID = "30000000-0000-0000-0000-000000000003";
const UNOWNED_LESSON_ID = "30000000-0000-0000-0000-000000000001";
const CS101_AR = "مقدمة في البرمجة CS101";
const EVIDENCE = process.env.GRADEX_SIDEBAR_EVIDENCE_DIR;

async function dashboardFor(browser: Browser, account: { email: string; accountID: string }, locale: "ar" | "en") {
  const context = await browser.newContext({ locale: locale === "ar" ? "ar-EG" : "en-US", viewport: { width: 1280, height: 900 } });
  await installIssuedSession(context, issueRotatingSession(account));
  const page = await context.newPage();
  await page.goto(`/${locale}/learn/dashboard`);
  return { context, page };
}

test.describe("D-119 item 13: My Learning names what the Student owns", () => {
  test("a Section owner's card says 1 of 2 sections, in English and in Arabic", async ({ browser }) => {
    const { context, page } = await dashboardFor(browser, SECTION_OWNER, "en");
    const card = page.locator("main article").filter({ hasText: CS101 });
    await expect(card).toHaveCount(1);
    const ownership = card.getByTestId("course-ownership");
    await expect(ownership).toHaveText("1 of 2 sections");
    await expect(ownership).toHaveAttribute("data-ownership", "SECTIONS");
    await expect(card.getByText("Other sections of this course are in the store.")).toBeVisible();
    const results = await new AxeBuilder({ page }).include("main article").withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
    expect(results.violations.map((violation) => violation.id)).toEqual([]);
    if (EVIDENCE) await card.screenshot({ path: `${EVIDENCE}/ownership-sections-en.png` });

    // The server says the same thing the card does.
    const session = issueRotatingSession(SECTION_OWNER);
    const api = await playwrightRequest.newContext({
      baseURL: frontendOrigin(),
      extraHTTPHeaders: { Accept: "application/json", Origin: frontendOrigin(), Cookie: issuedSessionCookieHeader(session) },
    });
    const response = await api.get("/api/v1/learn/dashboard");
    expect(response.status(), await response.text()).toBe(200);
    const body = (await response.json()) as { courses: { course_id: string; access: unknown }[] };
    await api.dispose();
    expect(body.courses.find((course) => course.course_id === CS101_ID)?.access).toEqual({ scope: "SECTIONS", owned_sections: 1, total_sections: 2 });

    // The card does not promise every lesson, and its one action leads into the owned Section.
    await expect(card.getByText("You can open every lesson in the sections you own.")).toBeVisible();
    await expect(card.getByText("You can open every lesson.", { exact: true })).toHaveCount(0);
    await card.getByRole("link").first().click();
    await page.waitForURL(`**/en/learn/courses/${CS101_ID}/lessons/${OWNED_LESSON_ID}`);
    // The outline beside the Lesson shows the Section they do not own as outside their access.
    await expect(page.getByText("Not in your access")).toBeVisible();
    await expect(page.getByText("You can open every lesson in the sections you own.")).toBeVisible();

    // The course page's start action names no lesson it cannot keep: it is the owned Section's.
    await page.goto(`/en/learn/courses/${CS101_ID}`);
    const enter = page.getByTestId("enter-course");
    await expect(enter).toHaveText("Start learning");
    await expect(enter).toHaveAttribute("href", `/en/learn/courses/${CS101_ID}/lessons/${OWNED_LESSON_ID}`);

    // A lesson of the Section they do not own, opened by its address, is not served (the server
    // answers it as it answers a lesson that does not exist), and the page leads back to the course.
    await page.goto(`/en/learn/courses/${CS101_ID}/lessons/${UNOWNED_LESSON_ID}`);
    await expect(page.getByRole("heading", { name: "Learning is unavailable" })).toBeVisible();
    await expect(page.locator("video")).toHaveCount(0);
    const back = page.getByTestId("learning-unavailable-back");
    await expect(back).toHaveText("Back to the course");
    await back.click();
    await page.waitForURL(`**/en/learn/courses/${CS101_ID}`);

    // The public course page says they own part of it, not that their access ended, and leads in.
    await page.goto(`/en/catalog/${CS101_SLUG}`);
    const panel = page.getByTestId("course-access-panel");
    await expect(panel).toHaveAttribute("data-access-relationship", "SECTIONS_ACTIVE");
    await expect(page.getByTestId("course-access-message")).toHaveText(
      "You own part of this course. You can open every lesson in the sections you own.",
    );
    await expect(page.getByText("Your access to this course has ended.")).toHaveCount(0);
    await expect(page.getByTestId("course-access-go-to-course")).toHaveAttribute("href", `/en/learn/courses/${CS101_ID}`);
    await context.close();

    const arabic = await dashboardFor(browser, SECTION_OWNER, "ar");
    const arCard = arabic.page.locator("main article").filter({ hasText: CS101_AR });
    await expect(arCard.getByTestId("course-ownership")).toHaveText("الأقسام: 1 من 2");
    await expect(arCard.getByText("باقي أقسام هذا المقرر متاحة في المتجر.")).toBeVisible();
    if (EVIDENCE) await arCard.screenshot({ path: `${EVIDENCE}/ownership-sections-ar.png` });
    await arabic.context.close();
  });

  test("a Course-wide Student's card says Full course and gives no count", async ({ browser }) => {
    const { context, page } = await dashboardFor(browser, COURSE_WIDE, "en");
    const card = page.locator("main article").filter({ hasText: CS101 });
    await expect(card.getByTestId("course-ownership")).toHaveText("Full course");
    await expect(card.getByTestId("course-ownership")).toHaveAttribute("data-ownership", "COURSE");
    await expect(card.getByText("Other sections of this course are in the store.")).toHaveCount(0);
    if (EVIDENCE) await card.screenshot({ path: `${EVIDENCE}/ownership-course-en.png` });
    await context.close();

    const arabic = await dashboardFor(browser, COURSE_WIDE, "ar");
    await expect(arabic.page.locator("main article").filter({ hasText: CS101_AR }).getByTestId("course-ownership")).toHaveText("المقرر كاملًا");
    await arabic.context.close();
  });
});
