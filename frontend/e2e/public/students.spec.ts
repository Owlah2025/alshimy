import fs from "node:fs";
import type { Browser, Page } from "@playwright/test";
import { strings } from "../../src/lib/strings";
import { ADMIN, EXAMINED, examinee } from "../session/principals";
import { issueSession, signInWithSeededSession } from "../session/sign-in";
import { ageSignIn, answerAll, attemptOf, expectNoViolations, handIn, PHONE, phoneOf, requestsOf, submitWindow, words as student } from "./exam-room";
import { SHUJA } from "./pages";
import { expect, test } from "./test";

/**
 * US10 of 007 — an admin looks after the students (FR-042 to FR-045, SC-010 in part). The exam is that of «شرح متن أبي شجاع»:
 * four questions that the server counts, two attempts. Students 11 and 12 belong to this file alone.
 */

const words = strings.students;
const list = strings.attemptList;
const PASSWORD = "StudentPassword123!";

const lines = (page: Page) => page.getByTestId("students").getByRole("listitem");
const card = (page: Page) => page.getByTestId("student-account");
const stateWindow = (page: Page) => page.getByTestId("student-window");
const attempts = (page: Page) => page.getByTestId("attempts").getByRole("row");

async function desk(browser: Browser, path: string, viewport = { width: 1440, height: 900 }): Promise<Page> {
  const page = await signInWithSeededSession(await browser.newContext({ viewport }), ADMIN);
  await page.goto(path);
  return page;
}

async function search(page: Page, text: string) {
  await page.getByRole("searchbox", { name: words.search }).fill(text);
  await page.getByRole("search", { name: words.searchAria }).getByRole("button").click();
}

test("a student is found, renamed, stopped and opened again", async ({ browser }) => {
  test.setTimeout(120_000);
  const who = examinee(11);
  const phone = await phoneOf(browser, who);
  const page = await desk(browser, "/admin/settings?tab=students");

  await test.step("by another spelling of the name, and by the address", async () => {
    await expect(lines(page).first()).toBeVisible();
    await search(page, "فاطمه عادل");
    await expect(lines(page)).toHaveCount(1);
    await expect(lines(page)).toContainText("فاطمة عادل نبيل");
    await search(page, "لا أحد بهذا الاسم");
    await expect(page.getByRole("heading", { name: words.noMatch })).toBeVisible();
    await search(page, who.email);
    await expect(lines(page)).toHaveCount(1);
    // What was looked for stays out of the address (FR-046).
    await expect(page).toHaveURL(/\/admin\/settings\?tab=students$/);
    await lines(page).getByRole("link").click();
    await expect(page).toHaveURL(new RegExp(`/admin/students/${who.accountID}$`));
  });

  await test.step("a new name", async () => {
    await expect(card(page)).toContainText(who.email);
    await expect(page.getByText(words.noExams)).toBeVisible();
    await page.getByRole("button", { name: words.editAria }).click();
    const name = page.getByLabel(words.name);
    await expect(name).toBeFocused();
    await name.fill("فاطمة عادل");
    await page.getByRole("button", { name: words.save }).click();
    await expect(page.getByText(words.mistakes.TOO_FEW_WORDS)).toBeVisible();
    await name.fill("فاطمة عادل منير");
    await page.getByRole("button", { name: words.save }).click();
    await expect(page.getByText(words.renamed)).toBeVisible();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("فاطمة عادل منير");
    await phone.reload();
    await expect(phone.getByTestId("account-name")).toContainText("فاطمة عادل منير");
  });

  await test.step("stopped, after the password of the admin", async () => {
    ageSignIn(ADMIN, "11m");
    await page.getByRole("button", { name: words.suspend }).click();
    const window = stateWindow(page);
    const confirm = window.getByRole("button", { name: words.suspend });
    await expect(confirm).toBeDisabled();
    await window.getByLabel(words.stop.reason).selectOption("other");
    await confirm.click();
    const password = window.getByLabel(words.again.label);
    await expect(password).toBeFocused();
    await expect(confirm).toBeDisabled();
    await expectNoViolations(page, "the window that asks for the password");
    await password.fill("ليست كلمة السر");
    await confirm.click();
    await expect(window.getByText(words.again.wrong)).toBeVisible();
    await expect(password).toHaveValue("");
    await password.fill(PASSWORD);
    await confirm.click();
    await expect(page.getByText(words.suspended)).toBeVisible();
    await expect(page.getByTestId("student-state")).toHaveText(words.states.suspended);
  });

  await test.step("the student is out and does not get in", async () => {
    await phone.goto("/me");
    await expect(phone).toHaveURL(/\/auth\/login/);
    expect(() => issueSession(who)).toThrow();
  });

  await test.step("opened again, without asking twice for the password", async () => {
    await page.getByRole("button", { name: words.reinstate }).click();
    await stateWindow(page).getByRole("button", { name: words.reinstate }).click();
    await expect(page.getByText(words.reinstated)).toBeVisible();
    await expect(page.getByTestId("student-state")).toHaveText(words.states.active);
    await phoneOf(browser, who);
  });
});

test("the attempts of an exam: the file, and one deleted so that the student begins again", async ({ browser }) => {
  test.setTimeout(120_000);
  const who = examinee(12);
  const NAME = "كريم نبيل عادل";
  // Both attempts are used up.
  const api = await requestsOf(who);
  for (const right of [0, 1]) await api.submit(await api.begin(SHUJA.slug), right);
  await api.close();
  const phone = await phoneOf(browser, who);
  await phone.goto(`/exams/${SHUJA.slug}`);
  await expect(phone.getByRole("button", { name: student.start.now })).toHaveCount(0);

  const page = await desk(browser, `/admin/exams/${SHUJA.id}`);
  await page.getByRole("navigation", { name: list.tabsAria }).getByRole("link", { name: list.tabs.attempts }).click();
  const mine = attempts(page).filter({ hasText: NAME });
  await expect(mine).toHaveCount(2);

  await test.step("the filter keeps its place in the address", async () => {
    await page.getByRole("navigation", { name: list.filterAria }).getByRole("link", { name: list.filters.passed }).click();
    await expect(page).toHaveURL(/tab=attempts&state=passed$/);
    await expect(mine).toHaveCount(0);
    await page.getByRole("navigation", { name: list.filterAria }).getByRole("link", { name: list.filters.failed }).click();
    await expect(mine).toHaveCount(2);
  });

  await test.step("the file", async () => {
    const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("link", { name: list.file }).click()]);
    expect(download.suggestedFilename()).toMatch(/\.csv$/);
    const text = fs.readFileSync(await download.path(), "utf-8");
    // The mark that lets a spreadsheet read Arabic.
    expect(text.startsWith("\uFEFF")).toBe(true);
    expect(text.split("\n").filter((line) => line.includes(who.email) && line.includes(NAME))).toHaveLength(2);
    await page.waitForLoadState();
  });

  await test.step("deleted", async () => {
    await mine.first().getByRole("link").click();
    await expect(page.getByTestId("counted")).toContainText("سؤال تجريبي 1");
    await page.getByRole("button", { name: strings.grading.remove.button }).click();
    const window = page.getByTestId("delete-window");
    await expect(window).toContainText(strings.grading.remove.body);
    await window.getByRole("button", { name: strings.grading.remove.button }).click();
    await expect(page).toHaveURL(new RegExp(`/admin/exams/${SHUJA.id}\\?tab=attempts$`));
    await expect(mine).toHaveCount(1);
  });

  await test.step("the student begins again", async () => {
    await phone.reload();
    await phone.getByRole("button", { name: student.start.now }).click();
    await phone.getByRole("button", { name: student.start.yes }).click();
    await expect(phone).toHaveURL(/\/me\/attempts\//);
    const id = attemptOf(phone);
    await answerAll(phone);
    await handIn(phone).click();
    await submitWindow(phone).getByRole("button", { name: student.submit.yes }).click();
    await expect(phone.getByTestId("attempt-graded")).toBeVisible();
    await page.goto(`/admin/students/${who.accountID}`);
    const passed = page.getByTestId("student-exams").getByRole("listitem").filter({ hasText: list.states.passed });
    await expect(passed.getByRole("link")).toHaveAttribute("href", `/admin/grading/${id}`);
  });
});

test("the pages of the students have no violations and fit on a phone", async ({ browser }) => {
  test.setTimeout(180_000);
  const { graded } = EXAMINED;
  const page = await desk(browser, "/admin");
  for (const path of ["/admin", "/admin/settings?tab=students", `/admin/students/${graded.accountID}`, `/admin/exams/${SHUJA.id}?tab=attempts`]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    if (path.endsWith("students")) await expect(lines(page).first()).toBeVisible();
    for (const viewport of [PHONE, { width: 1440, height: 900 }]) {
      await page.setViewportSize(viewport);
      await expectNoViolations(page, `${path} at ${viewport.width}px`);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `${path} at ${viewport.width}px`).toBe(true);
    }
  }
});
