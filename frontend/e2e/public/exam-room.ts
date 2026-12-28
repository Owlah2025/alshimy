import { execFileSync } from "node:child_process";
import fs from "node:fs";
import AxeBuilder from "@axe-core/playwright";
import { expect, request, type Browser, type BrowserContext, type Page } from "@playwright/test";
import { e2eDatabaseEnvironment, RUN_STATE_FILE_PATH, SEED_BINARY_PATH } from "../../src/lib/api/e2e-infrastructure";
import { frontendOrigin } from "../../src/lib/api/e2e-ports";
import type { Paper, SheetAnswer } from "../../src/lib/api/attempts";
import { strings } from "../../src/lib/strings";
import type { SeededPrincipal } from "../session/principals";
import { issueSession, signInWithSeededSession } from "../session/sign-in";

/** What the specs of a student in an exam share (US6 and US7 of 007). Every text of an exam is «سؤال تجريبي {n}» or «اختيار {n}». */

export const words = strings.attempt;
export const PHONE = { width: 390, height: 844 };

const WCAG = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

export async function expectNoViolations(page: Page, label: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${colorScheme}`).toEqual([]);
  }
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "no-preference" });
}

/** A phone of this student. Its first page of the account gives it the mark, as the sign-in page does. */
export async function phoneOf(browser: Browser, who: SeededPrincipal, viewport = PHONE): Promise<Page> {
  const context: BrowserContext = await browser.newContext({ viewport });
  const page = await signInWithSeededSession(context, who);
  await page.goto("/me");
  await expect(page.getByTestId("account-name")).toBeVisible();
  return page;
}

/** Requests of this student's page, without the page. */
export async function requestsOf(who: SeededPrincipal) {
  const session = issueSession(who);
  const api = await request.newContext({
    baseURL: frontendOrigin(),
    extraHTTPHeaders: { Cookie: `${session.cookie_name}=${session.cookie_value}`, Origin: frontendOrigin(), "X-CSRF-Token": session.csrf_token },
  });
  const send = async <T>(method: "GET" | "POST" | "PUT", path: string, data?: unknown): Promise<T> => {
    const response = await api.fetch(`/api/v1/me${path}`, { method, data });
    if (!response.ok()) throw new Error(`${method} ${path}: ${response.status()} ${await response.text()}`);
    return (await response.json()) as T;
  };
  return {
    send,
    /** Begins an attempt, as «ابدأ دلوقتي» does. */
    begin: async (slug: string) => (await send<{ id: string }>("POST", "/attempts", { series: slug })).id,
    /** Hands an attempt in with the first `right` questions that are graded by themselves answered as they should be. `essays`: null leaves them empty. */
    async submit(attempt: string, right: number, essays: string | null = "إجابة تجريبية") {
      const paper = await send<Paper>("POST", `/attempts/${attempt}/holder`, { after: null, as: null });
      const answers = [...paper.questions]
        .sort((a, b) => numberIn(a.text) - numberIn(b.text))
        .map((question): SheetAnswer => {
          if (question.kind === "essay") return { question: question.id, essay: essays };
          const isRight = right > 0;
          right -= 1;
          if (question.kind === "true_false") return { question: question.id, choice: String(isRight) };
          const wanted = rightOption(numberIn(question.text));
          return { question: question.id, choice: question.options.find(({ text }) => (text === wanted) === isRight)!.id };
        });
      return send("POST", `/attempts/${attempt}/submission`, { holder: paper.holder, seq: paper.seq + 1, answers });
    },
    close: () => api.dispose(),
  };
}

const numberIn = (text: string) => Number(text.match(/\d+/)![0]);
/** The seeder's rule (`exams_test.go`). */
const rightOption = (question: number) => `اختيار ${(question % 4) + 1}`;

/** Makes a running attempt older, as if that much of its time had gone by: `19m30s`. */
export function ageAttempt(attempt: string, by: string): void {
  const { dbName } = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf-8"));
  execFileSync(SEED_BINARY_PATH, ["-age-attempt", attempt, "-by", by], { env: { ...process.env, ...e2eDatabaseEnvironment(dbName) }, stdio: "pipe" });
}

export const paper = (page: Page) => page.getByTestId("paper");
export const question = (page: Page) => paper(page).getByRole("heading", { level: 2 });
export const saved = (page: Page) => page.getByTestId("paper-saved");
export const essay = (page: Page) => page.getByLabel(words.paper.answer);
export const timer = (page: Page) => page.getByRole("timer");
export const next = (page: Page) => paper(page).getByRole("button", { name: words.paper.next });
export const handIn = (page: Page) => paper(page).getByRole("button", { name: words.submit.button });
export const submitWindow = (page: Page) => page.getByTestId("submit-window");
export const attemptOf = (page: Page) => page.url().match(/\/me\/attempts\/([0-9a-f-]{36})$/)![1];

/** Leads to the question with this number in the version, wherever this attempt has it. */
export async function goTo(page: Page, number: number) {
  await expect(paper(page)).toBeVisible();
  const marks = paper(page).getByRole("list", { name: words.paper.questions }).getByRole("button");
  for (let at = 0; at < (await marks.count()); at += 1) {
    await marks.nth(at).click();
    if ((await question(page).textContent()) === `سؤال تجريبي ${number}`) return;
  }
  throw new Error(`No question ${number}.`);
}

/** Answers the question that is open as it should be, or wrongly, or an essay with a text that says nothing. */
export async function answer(page: Page, right = true) {
  const number = numberIn((await question(page).textContent())!);
  if (await essay(page).isVisible()) return essay(page).fill(`إجابة تجريبية ${number}`);
  const options = page.getByRole("radiogroup");
  const trueOrFalse = await options.getByRole("radio", { name: words.paper.right.true, exact: true }).count();
  const wanted = trueOrFalse ? words.paper.right[String(right)] : right ? rightOption(number) : rightOption(number + 1);
  await options.getByRole("radio", { name: wanted, exact: true }).check();
}

/** Goes through all questions from the first, and answers each. */
export async function answerAll(page: Page, wrong: number[] = []) {
  await paper(page).getByRole("list", { name: words.paper.questions }).getByRole("button").first().click();
  for (;;) {
    await answer(page, !wrong.includes(numberIn((await question(page).textContent())!)));
    if (!(await next(page).isVisible())) return;
    await next(page).click();
  }
}

/** Makes the last sign-in of an account older, so that the panel asks for the password again: `11m`. */
export function ageSignIn(who: SeededPrincipal, by: string): void {
  const { dbName } = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf-8"));
  execFileSync(SEED_BINARY_PATH, ["-age-sign-in", who.email, "-by", by], { env: { ...process.env, ...e2eDatabaseEnvironment(dbName) }, stdio: "pipe" });
}
