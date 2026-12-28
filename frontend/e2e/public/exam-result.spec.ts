import type { Page } from "@playwright/test";
import { strings } from "../../src/lib/strings";
import { ADMIN, EXAMINED, examinee } from "../session/principals";
import { signInWithSeededSession } from "../session/sign-in";
import { expectNoViolations, phoneOf, requestsOf, words } from "./exam-room";
import { NAWAWI, SHUJA } from "./pages";
import { expect, test } from "./test";

/** US7 of 007 — what a student sees after an attempt (FR-034 to FR-037; D15 to D17). The attempts are those of the seeder. */

const REMARK = "تعليق المصحح: [تعليق المصحح]";
const graded = (page: Page) => page.getByTestId("attempt-graded");
const review = (page: Page) => page.getByTestId("attempt-review");
const marks = (page: Page) => page.getByTestId("essay-marks");
const exams = (page: Page) => page.getByTestId("own-exams");

/** Opens an attempt from «حسابي», as a student does. */
async function openFrom(page: Page, series: string, line: string) {
  await page.goto("/me");
  await exams(page).getByRole("listitem").filter({ hasText: series }).getByRole("link", { name: line }).first().click();
  await expect(page).toHaveURL(/\/me\/attempts\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(`اختبار ${series}`);
}

test("a passed attempt has its points in both parts, the right answers and what the grader wrote", async ({ browser }) => {
  const page = await phoneOf(browser, EXAMINED.graded);
  await expect(exams(page).getByRole("listitem").filter({ hasText: NAWAWI.title }).first()).toContainText("أفضل نتيجة 80% · ناجح · 2 من 3 محاولات");
  await openFrom(page, NAWAWI.title, "80% · ناجح");
  await expect(graded(page)).toContainText("80%");
  await expect(graded(page)).toContainText("12 من 15");
  await expect(graded(page).getByRole("heading", { level: 2 })).toHaveText("ناجح، بارك الله فيك");
  await expect(graded(page)).toContainText("المحاولة 2 من 3 · أفضل نتيجة");
  await expect(graded(page)).toContainText("الاختياري 3 من 5 · المقالي 9 من 10");
  // The ijazah comes with 008.
  await expect(graded(page)).not.toContainText("الإجازة");
  await expect(graded(page).getByRole("link", { name: words.graded.again })).toHaveCount(0);

  await expect(marks(page)).toHaveCount(0);
  const rows = review(page).getByRole("listitem");
  await expect(rows).toHaveCount(7);
  await expect(rows.nth(0)).toContainText("إجابة صحيحة");
  await expect(rows.nth(0)).toContainText("إجابتك: اختيار 2");
  await expect(rows.nth(0)).toContainText("توضيح تجريبي 1");
  await expect(rows.nth(3)).toContainText("إجابة غلط");
  await expect(rows.nth(3)).toContainText("إجابتك: خطأ");
  await expect(rows.nth(3)).toContainText("الصحيح: صح");
  await expect(rows.nth(4)).toContainText(words.graded.empty);
  await expect(rows.nth(4)).toContainText("الصحيح: اختيار 2");
  await expect(rows.nth(6)).toContainText("4 من 5");
  await expect(rows.nth(6)).toContainText("إجابتك: إجابة تجريبية 2");
  await expect(rows.nth(6)).toContainText(REMARK);
  // The points of the model answer are the grader's.
  await expect(page.locator("body")).not.toContainText("نقاط الإجابة");
  await expectNoViolations(page, "a passed attempt");

  await graded(page).getByRole("link", { name: words.toAccount }).click();
  await expect(page).toHaveURL(/\/me$/);
  await page.context().close();
});

test("a failed attempt with others left has the marks of its essays, and no right answer", async ({ browser }) => {
  const page = await phoneOf(browser, EXAMINED.failed);
  const answers: string[] = [];
  page.on("response", async (response) => {
    if (response.url().includes("/api/v1/me/")) answers.push(await response.text().catch(() => ""));
  });
  await openFrom(page, NAWAWI.title, "40% · لم تنجح");
  await expect(graded(page).getByRole("heading", { level: 2 })).toHaveText("لم تنجح هذه المرة");
  await expect(graded(page)).toContainText("المحاولة 1 من 3 · باقي لك 2");
  await expect(graded(page)).toContainText(words.graded.after.pass_or_last);
  await expect(review(page)).toHaveCount(0);
  const rows = marks(page).getByRole("listitem");
  await expect(rows).toHaveText([new RegExp(`السؤال المقالي 1.*${REMARK.replace(/[[\]]/g, "\\$&")}`), /السؤال المقالي 2$/]);
  await expect(rows.first()).toContainText("4 من 5");
  await expect(rows.last()).toContainText("0 من 5");
  expect(answers.length).toBeGreaterThan(0);
  for (const told of [...answers, await page.content()]) expect(told).not.toMatch(/سؤال تجريبي \d|اختيار \d|توضيح تجريبي|نقاط الإجابة/);
  await expectNoViolations(page, "a failed attempt");

  await graded(page).getByRole("link", { name: words.graded.again }).click();
  await expect(page).toHaveURL(`/exams/${encodeURIComponent(NAWAWI.slug)}`);
  await expect(page.getByTestId("exam-start")).toContainText("باقي لك محاولتين");
  await expect(page.getByRole("button", { name: words.start.now })).toBeVisible();
  await page.context().close();
});

test("where the answers open after each attempt they are there, and close while another one runs", async ({ browser }) => {
  const api = await requestsOf(examinee(2));
  const first = await api.begin(SHUJA.slug);
  await api.submit(first, 2);
  const page = await phoneOf(browser, examinee(2));
  await openFrom(page, SHUJA.title, "50% · لم تنجح");
  await expect(review(page).getByRole("listitem")).toHaveCount(4);
  await expect(graded(page).getByRole("link", { name: words.graded.again })).toBeVisible();

  const second = await api.begin(SHUJA.slug);
  await page.reload();
  await expect(graded(page)).toContainText(words.graded.after.running);
  await expect(review(page)).toHaveCount(0);
  await expect(graded(page).getByRole("link", { name: words.graded.again })).toHaveCount(0);
  await page.goto("/me");
  // An attempt at another exam, of another file, may still run beside it.
  const running = exams(page).getByRole("link", { name: words.start.goOn }).and(page.locator(`a[href="/me/attempts/${second}"]`));
  await expect(running).toContainText(/باقي (9:\d\d|10:00)/);

  await api.submit(second, 4);
  await api.close();
  await openFrom(page, SHUJA.title, "50% · لم تنجح");
  await expect(review(page).getByRole("listitem")).toHaveCount(4);
  await openFrom(page, SHUJA.title, "100% · ناجح");
  await expect(graded(page)).toContainText("المحاولة 2 من 2 · أفضل نتيجة");
  await page.context().close();
});

test("without an attempt left the exam leads to the best result", async ({ browser }) => {
  const page = await phoneOf(browser, EXAMINED.waiting);
  await page.goto(`/series/${encodeURIComponent(SHUJA.slug)}`);
  await expect(page.getByTestId("exam-standing")).toHaveText("خلّصت محاولاتك · أفضل نتيجة 50%");
  await page.goto(`/exams/${encodeURIComponent(SHUJA.slug)}`);
  await expect(page.getByTestId("exam-start")).toContainText(words.refused.NO_ATTEMPTS_LEFT);
  await expect(page.getByRole("button", { name: words.start.now })).toHaveCount(0);
  await page.getByRole("link", { name: words.start.result }).click();
  await expect(graded(page)).toContainText("50%");
  await expect(graded(page)).toContainText("المحاولة 2 من 2");
  await expect(graded(page)).not.toContainText("باقي لك");
  await expect(review(page)).toBeVisible();
  await page.context().close();
});

test("an attempt that waits, and one that is looked at again, show no result", async ({ browser }) => {
  for (const [who, line, title, sentence] of [
    [EXAMINED.waiting, "بانتظار التصحيح", words.waiting.title, words.submittedBy.server],
    [EXAMINED.reopened, "بتتراجع", words.waiting.reopenedTitle, words.waiting.reopened],
  ] as const) {
    const page = await phoneOf(browser, who);
    await openFrom(page, NAWAWI.title, line);
    const waiting = page.getByTestId("attempt-waiting");
    await expect(waiting.getByRole("heading", { level: 2 })).toHaveText(title);
    await expect(waiting).toContainText(sentence);
    await expect(waiting).toContainText("بانتظار التصحيح · من 10");
    await expect(waiting).toContainText(words.refused.AWAITING_GRADING);
    await expect(page.locator("main")).not.toContainText("%");
    await expect(page.locator("main")).not.toContainText("[تعليق المصحح]");
    await expectNoViolations(page, line);

    await page.goto(`/series/${encodeURIComponent(NAWAWI.slug)}`);
    await expect(page.getByTestId("exam-standing")).toHaveText(line);
    await page.goto(`/exams/${encodeURIComponent(NAWAWI.slug)}`);
    await expect(page.getByTestId("exam-start")).toContainText(words.refused.AWAITING_GRADING);
    await expect(page.getByRole("button", { name: words.start.now })).toHaveCount(0);
    await page.context().close();
  }
});

test("another student's attempt is not found, and one that is nobody's looks the same", async ({ browser }) => {
  const page = await phoneOf(browser, EXAMINED.graded);
  await openFrom(page, NAWAWI.title, "80% · ناجح");
  const address = page.url();
  const other = await phoneOf(browser, EXAMINED.failed);
  const seen: string[] = [];
  for (const path of [address, "/me/attempts/a77e3000-0000-0000-0000-999999999999"]) {
    await other.goto(path);
    await expect(other.getByRole("heading", { level: 1 })).toHaveText(strings.notFound.title);
    seen.push(await other.locator("main").innerText());
  }
  expect(seen[0]).toBe(seen[1]);
  await other.context().close();
  expect((await page.goto("/me/attempts/1"))!.status()).toBe(404);
  await page.context().close();

  const admin = await signInWithSeededSession(await browser.newContext(), ADMIN);
  await admin.goto(address);
  await expect(admin).toHaveURL(/\/admin(\/|$)/);
  await admin.context().close();
});

test("after signing out the way back shows nothing of the result", async ({ browser }) => {
  const page = await phoneOf(browser, EXAMINED.failed);
  await openFrom(page, NAWAWI.title, "40% · لم تنجح");
  await expect(graded(page)).toBeVisible();
  const address = page.url();
  await page.getByTestId("attempt-graded").getByRole("link", { name: words.toAccount }).click();
  await page.getByRole("button", { name: strings.auth.session.signOut, exact: true }).click();
  await expect(page).toHaveURL(/\/auth\/login/);
  await page.goBack();
  await expect(page).toHaveURL(/\/auth\/login/);
  await page.goto(address);
  await expect(page).toHaveURL(new RegExp(`/auth/login\\?returnTo=${encodeURIComponent(new URL(address).pathname)}$`));
  await expect(page.locator("body")).not.toContainText(NAWAWI.title);
  expect(await page.evaluate(() => Object.keys(sessionStorage).filter((key) => key.includes("paper")))).toEqual([]);
  await page.context().close();
});
