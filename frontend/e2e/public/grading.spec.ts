import type { Browser, Page } from "@playwright/test";
import { strings } from "../../src/lib/strings";
import type { WholeAttempt } from "../../src/lib/api/admin-attempts";
import { ADMIN, EXAMINED, examinee, type SeededPrincipal } from "../session/principals";
import { signInWithSeededSession } from "../session/sign-in";
import { signedInAdmin } from "./admin-api";
import { answerAll, attemptOf, expectNoViolations, handIn, PHONE, phoneOf, requestsOf, submitWindow, words as student } from "./exam-room";
import { NAWAWI } from "./pages";
import { expect, test } from "./test";

/**
 * US8 of 007 — an admin grades essays (FR-038 to FR-040, SC-008), and with it the end of M7. The exam has 15 points, 10 of them
 * for its two essays, and 60% pass. The two attempts of the seeder that wait stay as they are.
 */

const words = strings.grading;
const REMARK = "[تعليق المصحح]";

const queue = (page: Page) => page.getByTestId("queue");
const rowOf = (page: Page, name: string) => queue(page).getByRole("listitem").filter({ hasText: name });
const attempt = (page: Page) => page.getByTestId("attempt");
const essay = (page: Page, number: number) => page.getByTestId("essay").nth(number - 1);
const points = (page: Page, number: number, value: number) => essay(page, number).getByRole("radio", { name: String(value), exact: true });
const comment = (page: Page, number: number) => essay(page, number).getByLabel(words.comment);
const saved = (page: Page, number: number) => essay(page, number).getByText(words.states.saved, { exact: true });
const sum = (page: Page) => page.getByTestId("sum");
const release = (page: Page) => page.getByRole("button", { name: words.release });

async function desk(browser: Browser, path = "/admin/grading", viewport = { width: 1440, height: 900 }): Promise<Page> {
  const page = await signInWithSeededSession(await browser.newContext({ viewport }), ADMIN);
  await page.goto(path);
  return page;
}

/** An attempt that waits, with its student. */
async function handedIn(who: SeededPrincipal, right: number, essays?: string | null) {
  const api = await requestsOf(who);
  const id = await api.begin(NAWAWI.slug);
  await api.submit(id, right, essays);
  return { id, read: () => api.send<{ state: string; percent?: number; essay_marks?: { points: number; comment: string | null }[] }>("GET", `/attempts/${id}`), close: api.close };
}

test("from the phone of a student to «ناجح» with a comment, taken back and released again", async ({ browser }) => {
  test.setTimeout(120_000);
  const NAME = "سلمى طارق أحمد";
  const phone = await phoneOf(browser, examinee(4));
  await test.step("the student hands in two essays", async () => {
    await phone.goto(`/exams/${NAWAWI.slug}`);
    await phone.getByRole("button", { name: student.start.now }).click();
    await phone.getByRole("button", { name: student.start.yes }).click();
    await expect(phone).toHaveURL(/\/me\/attempts\//);
    await answerAll(phone, [2]);
    await handIn(phone).click();
    await submitWindow(phone).getByRole("button", { name: student.submit.yes }).click();
    await expect(phone.getByTestId("attempt-waiting")).toBeVisible();
  });
  const id = attemptOf(phone);

  await test.step("an admin finds it in the list, and gives the first points", async () => {
    const page = await desk(browser);
    // The one that waits the longest stands beside the list.
    await expect(queue(page).getByRole("listitem").first().getByRole("link")).toHaveAttribute("aria-current", "true");
    await expect(rowOf(page, NAME)).toContainText(`${NAWAWI.title} · محاولة 1`);
    await expect(rowOf(page, NAME)).toContainText("الاختياري 4 من 5");
    await expect(rowOf(page, NAME)).toContainText(words.tags.waiting);
    await expect(page.locator("main")).not.toContainText("@example.test");
    const waiting = await queue(page).getByRole("listitem").count();
    await expect(page.getByTestId("admin-sidebar").getByTestId("waiting-grading")).toContainText(String(waiting));
    await expect(page.locator("main header").first()).toContainText(words.waiting(waiting));

    await rowOf(page, NAME).getByRole("link").click();
    await expect(page).toHaveURL(`/admin/grading/${id}`);
    await expect(attempt(page).getByRole("heading", { level: 2 })).toBeFocused();
    await expect(attempt(page).getByRole("heading", { level: 2 })).toHaveText(NAME);
    await expect(attempt(page)).toContainText("محاولة 1 من 3 · اتسلّمت");
    await expect(page.getByTestId("essay")).toHaveCount(2);
    await expect(essay(page, 1)).toContainText("سؤال تجريبي 6");
    await expect(essay(page, 1).getByTestId("essay-answer")).toHaveText("إجابة تجريبية 6");
    await expect(essay(page, 1)).toContainText(words.notesFor);
    await expect(sum(page)).toHaveText("المجموع: 4 من 15 لحد دلوقتي");
    await expect(release(page)).toHaveAttribute("aria-disabled", "true");
    await expect(release(page)).toHaveAccessibleDescription(words.chooseAll);

    await points(page, 1, 5).check();
    await expect(saved(page, 1)).toBeVisible();
    await expect(sum(page)).toHaveText("المجموع: 9 من 15 لحد دلوقتي");
    await comment(page, 2).fill(REMARK);
    // The last words are not on their way yet when the page is left.
    await page.goto("about:blank");
    await expect(async () => {
      await page.goto(`/admin/grading/${id}`);
      await expect(comment(page, 2)).toHaveValue(REMARK, { timeout: 1_000 });
    }).toPass();
    await page.context().close();
  });
  // The student sees nothing of it.
  await phone.reload();
  await expect(phone.getByTestId("attempt-waiting")).not.toContainText(REMARK);

  const page = await desk(browser, `/admin/grading/${id}`);
  await test.step("everything is there again, and the result goes out once every essay has points", async () => {
    await expect(points(page, 1, 5)).toBeChecked();
    await expect(comment(page, 2)).toHaveValue(REMARK);
    await release(page).click({ force: true });
    await expect(attempt(page)).toHaveAttribute("data-state", "waiting");
    await points(page, 2, 4).check();
    await expect(sum(page)).toHaveText("المجموع: 13 من 15 (86%)");
    await expect(release(page)).toHaveAccessibleDescription(words.willShow(words.verdicts.passed));
    await expectNoViolations(page, "an attempt with its points");
    await release(page).click();
    await expect(page.getByTestId("released")).toHaveText(words.released(NAME, 13, 15, words.verdicts.passed));
    await expect(rowOf(page, NAME)).toContainText(words.tags.done);
    // The next one opens.
    await expect(page).not.toHaveURL(`/admin/grading/${id}`);
    await expect(attempt(page)).toHaveAttribute("data-state", "waiting");
    await expect(attempt(page).getByRole("heading", { level: 2 })).toBeFocused();
  });

  await test.step("the student is told", async () => {
    await phone.goto("/me");
    await phone.getByTestId("own-exams").getByRole("link", { name: "86% · ناجح" }).click();
    await expect(phone.getByTestId("attempt-graded")).toContainText("13 من 15");
    await expect(phone.getByTestId("attempt-graded")).toContainText(student.graded.comment(REMARK));
  });

  await test.step("it is taken back, and released with other points", async () => {
    await rowOf(page, NAME).getByRole("link").click();
    await expect(attempt(page)).toHaveAttribute("data-state", "graded");
    await expect(sum(page)).toHaveText("المجموع: 13 من 15 (86%)");
    await expect(page.getByRole("radio")).toHaveCount(0);
    await expect(release(page)).toHaveCount(0);
    await page.getByRole("button", { name: words.reopen.button }).click();
    const sure = page.getByRole("dialog", { name: words.reopen.title });
    await expect(sure).toContainText(words.reopen.body);
    await sure.getByRole("button", { name: words.reopen.button }).click();
    await expect(page.getByTestId("said")).toHaveText(words.reopen.done);
    await expect(rowOf(page, NAME)).toContainText(words.tags.waiting);
    await phone.reload();
    await expect(phone.getByTestId("attempt-waiting")).toContainText(student.waiting.reopened);
    await expect(phone.locator("main")).not.toContainText("86%");

    await expect(points(page, 2, 4)).toBeChecked();
    await expect(comment(page, 2)).toHaveValue(REMARK);
    await points(page, 1, 0).check();
    await points(page, 2, 1).check();
    await expect(sum(page)).toHaveText("المجموع: 5 من 15 (33%)");
    await release(page).click();
    await expect(page.getByTestId("released")).toHaveText(words.released(NAME, 5, 15, words.verdicts.failed));
    await phone.reload();
    await expect(phone.getByTestId("attempt-graded")).toContainText("33%");
  });
  await page.context().close();
  await phone.context().close();
});

test("two admins at one attempt: nobody writes over the other, and only one of them releases it", async ({ browser }) => {
  const { id, read, close } = await handedIn(examinee(6), 5);
  const other = await signedInAdmin();
  const give = async (which: number, given: number, says: string | null) => {
    const { version, questions } = (await other.send("GET", `/attempts/${id}`)) as WholeAttempt;
    const essays = questions.filter(({ question }) => question.kind === "essay");
    await other.send("PUT", `/attempts/${id}/scores`, { question: essays[which - 1].question.id, points: given, comment: says }, version);
  };
  const page = await desk(browser, `/admin/grading/${id}`);
  await expect(points(page, 1, 5)).toBeVisible();

  await give(1, 3, null);
  await comment(page, 1).fill(REMARK);
  await expect(page.getByTestId("said")).toHaveText(words.old);
  await expect(points(page, 1, 3)).toBeChecked();
  await expect(comment(page, 1)).toHaveValue(REMARK);
  await expect(saved(page, 1)).toBeVisible();

  await points(page, 2, 5).check();
  await expect(saved(page, 2)).toBeVisible();
  await expect(sum(page)).toHaveText("المجموع: 13 من 15 (86%)");
  // What is released is what the page announced, or nothing.
  await give(2, 0, null);
  await release(page).click();
  await expect(sum(page)).toHaveText("المجموع: 8 من 15 (53%)");
  await expect(page.getByTestId("said")).toHaveText(words.old);
  expect((await read()).state).toBe("waiting");

  const { version } = (await other.send("GET", `/attempts/${id}`)) as WholeAttempt;
  await other.send("POST", `/attempts/${id}/release`, { total: 8 }, version);
  await points(page, 2, 5).check();
  await expect(page.getByTestId("said")).toContainText("اعتمد النتيجة دي دلوقتي.");
  await expect(attempt(page)).toHaveAttribute("data-state", "graded");
  await expect(sum(page)).toHaveText("المجموع: 8 من 15 (53%)");
  await expect(rowOf(page, "نور سعيد خالد")).toHaveCount(0);
  const result = await read();
  expect([result.state, result.percent, result.essay_marks]).toEqual(["graded", 53, [{ points: 3, of: 5, comment: REMARK }, { points: 0, of: 5, comment: null }]]);
  await other.close();
  await close();
  await page.context().close();
});

test("on a phone the list has the page and then the attempt, also with empty essays and without a connection", async ({ browser }) => {
  const { id, close } = await handedIn(examinee(5), 0, null);
  const page = await desk(browser, "/admin/grading", PHONE);
  await expect(queue(page)).toBeVisible();
  await expect(attempt(page)).toBeHidden();
  await expectNoViolations(page, "the list on a phone");
  await rowOf(page, "حسن محمود عمر").getByRole("link").click();
  await expect(page).toHaveURL(`/admin/grading/${id}`);
  await expect(attempt(page)).toBeVisible();
  await expect(queue(page)).toBeHidden();
  await expect(essay(page, 1).getByTestId("essay-answer")).toHaveText(words.noAnswer);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(PHONE.width);

  // Nothing was written, so 0 stands there already.
  await expect(points(page, 1, 0)).toBeChecked();
  await page.context().setOffline(true);
  await points(page, 1, 1).check();
  await expect(essay(page, 1)).toContainText(words.states.failed);
  await page.getByRole("link", { name: words.back }).click();
  await expect(page.getByRole("dialog", { name: strings.content.leave.title })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.context().setOffline(false);
  await expect(saved(page, 1)).toBeVisible({ timeout: 15_000 });
  await page.getByRole("link", { name: words.back }).click();
  await expect(page).toHaveURL("/admin/grading");
  await expect(queue(page)).toBeVisible();
  await page.context().close();
  await close();
});

test("nobody reads along while a student writes, and nobody grades what was their own", async ({ browser }) => {
  const api = await requestsOf(examinee(3));
  const running = await api.begin(NAWAWI.slug);
  const page = await desk(browser, `/admin/grading/${running}`);
  await expect(page.getByTestId("still-running")).toContainText("الطالب لسه جوه الاختبار.");
  await expect(page.locator("main")).not.toContainText("سؤال تجريبي");
  await api.submit(running, 1);
  await api.close();

  // A student who became an admin later. The server says so; here it is the answer that changes.
  await page.route(`**/api/v1/admin/attempts/${running}`, async (route) => {
    const whole = (await (await route.fetch()).json()) as WholeAttempt;
    await route.fulfill({ json: { ...whole, own: true, version: whole.version + 1 } });
  });
  await page.reload();
  await expect(page.getByTestId("own-attempt")).toHaveText(words.own);
  await expect(page.getByTestId("essay")).toHaveCount(0);
  await expect(release(page)).toHaveCount(0);
  await page.context().close();
});

test("without anything that waits the page says so", async ({ browser }) => {
  const page = await desk(browser, `/admin/exams`);
  await page.route("**/api/v1/admin/grading?page=1", (route) => route.fulfill({ json: { data: [], total: 0, page: 1, page_size: 50 } }));
  await page.getByTestId("admin-sidebar").getByRole("link", { name: strings.admin.items.grading }).click();
  await expect(page.getByRole("heading", { level: 2, name: words.empty })).toBeVisible();
  await expect(queue(page)).toHaveCount(0);
  await page.context().close();
});

test("the attempts of the seeder still wait", async ({ browser }) => {
  for (const who of [EXAMINED.waiting, EXAMINED.reopened]) {
    const phone = await phoneOf(browser, who);
    await expect(phone.getByTestId("own-exams")).toContainText(who === EXAMINED.waiting ? student.standing.waiting : student.standing.reopened);
    await phone.context().close();
  }
});
