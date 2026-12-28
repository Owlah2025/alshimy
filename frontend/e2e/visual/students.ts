import { expect, type BrowserContext, type Page, type Route } from "@playwright/test";
import type { AttemptLine, GradedAttempt, MyExam, Paper, ReviewedQuestion, WaitingAttempt } from "../../src/lib/api/attempts";
import type { StudentProfile, VerificationChallenge } from "../../src/lib/api/identity";
import { strings } from "../../src/lib/strings";
import { codeField, passwordField } from "../accounts";
import { NAWAWI } from "../public/pages";
import { EXAMINED, LISTENER, LOCKED_STUDENT, STUDENT, type SeededPrincipal } from "../session/principals";
import { issueSession, signInWithSeededSession } from "../session/sign-in";
import { ATTEMPT_PATH, type ACCOUNT_STATES, type ATTEMPT_STATES, type CARD_STATES, type SIGN_STATES, type START_STATES } from "./pages";
import { animationsOver } from "./steps";

/**
 * Accounts and exams of the students for the pictures (007, D1 to D17). Every name, question and answer is invented. What a
 * picture needs and the seeded data has not stands only in the answers that the browser gets: no account is made, no email
 * goes out and no attempt begins.
 */

const words = strings.attempt;
const auth = strings.auth;
const account = strings.account;
const ID = ATTEMPT_PATH.split("/").pop()!;
const NAME = "ليلى سعيد عمر";
const EMAIL = "name@example.com";
const REMARK = "[تعليق المصحح]";

/** The page keeps the server's time from the last answer, and the pictures have a fixed one. */
const reply = (route: Route, now: Date, json: unknown, status = 200) =>
  route.fulfill({ status, contentType: status < 400 ? "application/json" : "application/problem+json", headers: { date: now.toUTCString() }, body: JSON.stringify(json) });
const refuse = (route: Route, now: Date, status: number, code: string) => reply(route, now, { type: "about:blank", title: "Refused", status, code }, status);

/** Signing up and in, and a new password, up to the state (D1 to D6). */
export async function openSigning(page: Page, path: string, state: (typeof SIGN_STATES)[number], now: Date): Promise<void> {
  const verification: VerificationChallenge = {
    challenge_id: ID,
    masked_email: "n***@example.com",
    expires_at: new Date(now.getTime() + 600_000).toISOString(),
    resend_available_at: new Date(now.getTime() + 42_000).toISOString(),
    code_length: 6,
    maximum_attempts: 5,
  };
  for (const asks of ["student-registrations", "password-reset-requests"]) {
    await page.route(`**/api/v1/${asks}`, (route) => reply(route, now, { verification }, 202));
  }
  for (const proves of ["email-verification-codes", "password-reset-codes"]) {
    await page.route(`**/api/v1/${proves}`, (route) => {
      if (state === "code-wrong" || state === "stopped") return refuse(route, now, 400, "VERIFICATION_CODE_INVALID");
      return reply(route, now, proves === "password-reset-codes" ? { token: "picture", expires_at: verification.expires_at } : { role: "STUDENT", display_name: NAME, csrf_token: "picture" });
    });
  }
  await page.route("**/api/v1/password-resets", (route) => reply(route, now, { status: "PASSWORD_RESET" }));
  await page.route("**/api/v1/sessions", (route) => refuse(route, now, 401, "AUTHENTICATION_FAILED"));
  if (state === "full") {
    await page.route("**/api/v1/session/bootstrap", async (route) => {
      const response = await route.fetch();
      await route.fulfill({ response, json: { ...(await response.json()), email_until: "2026-12-18T22:00:00Z" } });
    });
  }

  await page.goto(path, { waitUntil: "networkidle" });
  const email = page.getByLabel(auth.signup.email);
  const press = (name: string) => page.getByRole("button", { name, exact: true }).click();
  const reset = path === "/auth/reset";
  if (state === "full") return expect(page.getByText(/وصلنا لحد الإيميلات النهارده/)).toBeVisible();
  if (state === "hint") {
    await page.getByLabel(auth.signup.name).fill("ليلى سعيد");
    await email.fill("name@gmial.com");
    await email.blur();
    return expect(page.getByRole("button", { name: /تقصد/ })).toBeVisible();
  }
  if (state === "wrong") {
    await page.getByLabel(auth.signup.name).fill("ليلى سعيد");
    await email.fill("name");
    await passwordField(page).fill("1234");
    await press(auth.signup.submit);
    return expect(page.getByText(auth.signup.noName)).toBeVisible();
  }
  if (state === "mistake") {
    await email.fill(EMAIL);
    await passwordField(page).fill("not-this-one");
    await press(auth.login.submit);
    return expect(page.getByText(auth.login.failed)).toBeVisible();
  }

  await email.fill(EMAIL);
  if (!reset) {
    await page.getByLabel(auth.signup.name).fill(NAME);
    await passwordField(page).fill("three words of mine");
  }
  await press(reset ? auth.recover.send : auth.signup.submit);
  await expect(codeField(page)).toBeFocused();
  if (state === "code") return codeField(page).fill("123");
  for (let tries = state === "stopped" ? 5 : 1; tries > 0; tries -= 1) {
    await codeField(page).fill("123456");
    // The sixth digit sends the first one by itself.
    if (state === "stopped" && tries < 5) await press(auth.code.submit);
    if (state === "stopped") await expect(codeField(page)).toHaveValue("");
  }
  if (state === "code-wrong") return expect(page.getByText(/الكود مش صح/)).toBeVisible();
  if (state === "stopped") return expect(page.getByText(auth.code.stopped)).toBeVisible();
  if (reset) {
    await expect(page.getByLabel(auth.recover.next, { exact: true })).toBeFocused();
    if (state === "password") return page.getByLabel(auth.recover.next, { exact: true }).fill("short");
    await page.getByLabel(auth.recover.next, { exact: true }).fill("three words of mine");
    await page.getByLabel(auth.recover.repeat).fill("three words of mine");
    await press(auth.recover.save);
  }
  await expect(page.getByTestId("auth-done")).toBeVisible();
}

const SERIES = { title: NAWAWI.title, slug: NAWAWI.slug };
const line = (number: number, rest: Partial<AttemptLine>): AttemptLine => ({
  id: ID,
  number,
  state: "graded",
  remaining_ms: null,
  submitted_at: "2026-12-16T17:06:00Z",
  percent: null,
  passed: null,
  reopened: false,
  ...rest,
});
const FAILED = line(1, { percent: 45, passed: false });
const best = (points: number, percent: number, passed: boolean): MyExam["best"] => ({ id: ID, points, total: 15, percent, passed });
const OPEN: MyExam = { state: "open", attempts_used: 0, attempts_left: 3, best: null, running: null, series: SERIES, attempts: [] };
const WAITS: MyExam = { ...OPEN, state: "waiting", attempts_used: 1, attempts_left: 2, attempts: [line(1, { state: "waiting" })] };
const PASSED: MyExam = { ...OPEN, state: "passed", attempts_used: 2, attempts_left: 1, best: best(12, 80, true), attempts: [FAILED, line(2, { percent: 80, passed: true })] };
const SPENT: MyExam = { ...OPEN, state: "no_attempts", attempts_used: 3, attempts_left: 0, best: best(8, 53, false), attempts: [FAILED, FAILED, FAILED] };
const RUNS: MyExam = { ...OPEN, state: "running", attempts_used: 1, attempts_left: 2, running: ID, attempts: [line(1, { state: "running", remaining_ms: 700_000, submitted_at: null })] };
const LEFT: MyExam = { ...OPEN, attempts_used: 1, attempts_left: 2, best: best(6, 45, false), attempts: [FAILED] };

const PROFILE: StudentProfile = { name: NAME, name_complete: true, name_locked: false, email: "graded@example.test", telegram: null };

/** A browser of this student, with the mark that its sign-in left. */
export async function studentPage(context: BrowserContext, who: SeededPrincipal): Promise<Page> {
  const page = await signInWithSeededSession(context, who);
  await page.addInitScript(() => window.localStorage.setItem("alshimy.account.v1", "1"));
  return page;
}

/** Who opens a page of a student in this state, or null for a visitor. */
export function studentOf(state: string | undefined): SeededPrincipal | null {
  if (state === undefined) return null;
  return ({ listening: LISTENER, empty: STUDENT, locked: LOCKED_STUDENT } as Record<string, SeededPrincipal>)[state] ?? EXAMINED.graded;
}

/** The page before an exam, as this student finds it (D12). */
export async function openStart(page: Page, path: string, state: (typeof START_STATES)[number]): Promise<void> {
  const mine = { waiting: WAITS, passed: PASSED, spent: SPENT, running: RUNS, closed: { ...OPEN, state: "closed" as const } }[state as string] ?? LEFT;
  await page.route("**/api/v1/me/exams/*", (route) => route.fulfill({ json: mine }));
  await page.route("**/api/v1/me", (route) => route.fulfill({ json: { ...PROFILE, name: state === "name" ? "ليلى سعيد" : NAME, name_complete: state !== "name" } }));
  await page.route("**/api/v1/me/attempts", (route) => refuse(route, new Date(), 409, "SIGN_IN_AGAIN"));
  await page.goto(path, { waitUntil: "networkidle" });
  const start = page.getByTestId("exam-start");
  await expect(start).toBeVisible();
  if (state !== "window" && state !== "again") return;
  await start.getByRole("button", { name: words.start.now }).click();
  const window = page.getByTestId("start-window");
  await expect(window).toBeVisible();
  if (state === "window") return animationsOver(page);
  await window.getByRole("button", { name: words.start.yes }).click();
  await expect(start).toContainText(words.refused.SIGN_IN_AGAIN);
}

/** The card of the exam on the page of its series. */
export async function openCard(page: Page, path: string, state: (typeof CARD_STATES)[number]): Promise<void> {
  const mine = { left: LEFT, running: RUNS, waiting: WAITS, passed: PASSED, spent: SPENT }[state];
  await page.route("**/api/v1/me/exams", (route) => route.fulfill({ json: { data: [mine] } }));
  await page.goto(path, { waitUntil: "networkidle" });
  const card = page.getByTestId("exam-card");
  if (state === "running") await expect(card).toContainText(words.start.goOn);
  else await expect(card.getByTestId("exam-standing")).toBeVisible();
  await card.evaluate((element) => element.scrollIntoView({ block: "center" }));
}

/** «حسابي» of a seeded student. */
export async function openAccount(page: Page, path: string, state: (typeof ACCOUNT_STATES)[number], who: SeededPrincipal, holdSessions: (page: Page) => Promise<void>): Promise<void> {
  // The list of the devices needs another one to show.
  issueSession(who);
  await page.goto(path, { waitUntil: "networkidle" });
  await expect(page.getByTestId("account-name")).toBeVisible();
  await holdSessions(page);
  if (state === "name") {
    await page.getByRole("button", { name: account.edit }).click();
    await page.getByLabel(auth.signup.name).fill("ليلى سعيد");
  }
  if (state === "telegram") {
    await page.route("**/api/v1/me/telegram", (route) => route.fulfill({ status: 201, json: { url: "https://t.me/alshimy_example_bot?start=picture", expires_at: "2026-12-18T07:10:00Z" } }));
    await page.route("https://t.me/**", (route) => route.fulfill({ body: "" }));
    await page.context().route("https://t.me/**", (route) => route.fulfill({ body: "" }));
    const [bot] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: account.telegram.link }).click()]);
    await expect(page.getByTestId("account-telegram")).toContainText(account.telegram.press);
    await bot.close();
  }
  if (state === "delete") {
    await page.getByRole("button", { name: account.remove.open }).click();
    await expect(page.getByTestId("delete-account")).toBeVisible();
    await animationsOver(page);
  }
}

const choices = [1, 2, 3, 4].map((option) => ({ id: `o${option}`, text: `اختيار ${option}` }));
const QUESTIONS: Paper["questions"] = [
  ...[1, 2, 3].map((n) => ({ id: `q${n}`, text: `سؤال تجريبي ${n}`, points: 1, kind: "choice" as const, options: choices })),
  { id: "q4", text: "سؤال تجريبي 4", points: 1, kind: "true_false" },
  { id: "q5", text: "سؤال تجريبي 5", points: 1, kind: "choice", options: choices },
  ...[6, 7].map((n) => ({ id: `q${n}`, text: `سؤال تجريبي ${n}`, points: 5, kind: "essay" as const, max_length: 1500 })),
];
const ESSAY = "إجابة تجريبية 1";
const ANSWERS = { q1: "o2", q2: "o1", q3: "o4", q4: "true", q6: ESSAY };

const ONE = { id: ID, series: SERIES, number: 2, attempts: 3, submitted_at: "2026-12-16T17:06:00Z", submitted_by: "student" as const };
const WAITING: WaitingAttempt = { ...ONE, state: "waiting", reopened: false, auto: { points: 4, of: 5 }, essays_of: 10 };
const reviewed = (n: number, mine: number, points: number): ReviewedQuestion => ({
  kind: "choice",
  text: `سؤال تجريبي ${n}`,
  options: choices,
  mine: mine === 0 ? null : `o${mine}`,
  right: `o${(n % 4) + 1}`,
  explanation: `توضيح تجريبي ${n}`,
  points,
  of: 1,
  comment: null,
});
const REVIEW: ReviewedQuestion[] = [
  reviewed(1, 2, 1),
  reviewed(2, 1, 0),
  { ...reviewed(4, 0, 1), kind: "true_false", mine: "true", right: "true", explanation: null } as ReviewedQuestion,
  reviewed(5, 0, 0),
  { kind: "essay", text: "سؤال تجريبي 6", mine: ESSAY, explanation: null, points: 5, of: 5, comment: null },
  { kind: "essay", text: "سؤال تجريبي 7", mine: "إجابة تجريبية 2", explanation: null, points: 4, of: 5, comment: REMARK },
];
const RESULT: GradedAttempt = {
  ...ONE,
  state: "graded",
  standing: PASSED,
  points: 12,
  total: 15,
  percent: 80,
  passed: true,
  auto: { points: 3, of: 5 },
  essays: { points: 9, of: 10 },
  essay_marks: [
    { points: 5, of: 5, comment: null },
    { points: 4, of: 5, comment: REMARK },
  ],
  review: REVIEW,
  review_after: null,
};
const NOT_PASSED: GradedAttempt = {
  ...RESULT,
  number: 1,
  standing: LEFT,
  points: 6,
  percent: 40,
  passed: false,
  auto: { points: 2, of: 5 },
  essays: { points: 4, of: 10 },
  essay_marks: [
    { points: 4, of: 5, comment: REMARK },
    { points: 0, of: 5, comment: null },
  ],
  review: null,
  review_after: "pass_or_last",
};
const SUBMITTED: Partial<Record<(typeof ATTEMPT_STATES)[number], WaitingAttempt | GradedAttempt>> = {
  waiting: WAITING,
  late: { ...WAITING, submitted_by: "deadline" },
  reopened: { ...WAITING, reopened: true },
  passed: RESULT,
  failed: NOT_PASSED,
  spent: { ...NOT_PASSED, number: 3, standing: SPENT, review: REVIEW, review_after: null },
  between: { ...NOT_PASSED, standing: { ...RUNS, best: LEFT.best }, review_after: "running" },
};

/** An attempt (D13 to D17). Its time stands still: it counts with a clock that a page cannot set. */
export async function openAttempt(page: Page, path: string, state: (typeof ATTEMPT_STATES)[number]): Promise<void> {
  await page.addInitScript(() => {
    window.performance.now = () => 1_000;
  });
  const done = SUBMITTED[state];
  const remaining_ms = state === "last" ? 47_000 : state === "over" ? 0 : 12 * 60_000 + 34_000;
  await page.route(`**/api/v1/me/attempts/${ID}`, (route) => route.fulfill({ json: done ?? { ...ONE, state: "running", remaining_ms } }));
  await page.route(`**/api/v1/me/attempts/${ID}/holder`, (route) =>
    route.fulfill({ json: { holder: ID, continues: false, seq: 1, remaining_ms, duration_min: 20, series: SERIES, questions: QUESTIONS, answers: ANSWERS } satisfies Paper }),
  );
  await page.route(`**/api/v1/me/attempts/${ID}/answers`, (route) => {
    if (state === "unsaved") return route.abort();
    if (state === "elsewhere") return refuse(route, new Date(), 409, "HELD_ELSEWHERE");
    return route.fulfill({ json: { seq: route.request().postDataJSON().seq, remaining_ms } });
  });
  // Nobody answers, so the page goes on handing in.
  await page.route(`**/api/v1/me/attempts/${ID}/submission`, () => undefined);
  await page.goto(path, { waitUntil: state === "over" ? "load" : "networkidle" });
  if (done) return expect(page.getByTestId(done.state === "waiting" ? "attempt-waiting" : "attempt-graded")).toBeVisible();
  if (state === "over") return expect(page.getByTestId("attempt-says")).toContainText(words.end.going);

  const paper = page.getByTestId("paper");
  await expect(paper).toBeVisible();
  const at = { choice: 2, last: 2, "true-false": 4, essay: 6, unsaved: 6, elsewhere: 6, submit: 7 }[state as string] ?? 1;
  await paper.getByRole("list", { name: words.paper.questions }).getByRole("button").nth(at - 1).click();
  await expect(paper.getByRole("heading", { level: 2 })).toHaveText(`سؤال تجريبي ${at}`);
  if (state === "unsaved" || state === "elsewhere") await page.getByLabel(words.paper.answer).fill("إجابة تجريبية 2");
  if (state === "unsaved") await expect(page.getByTestId("paper-saved")).toContainText(words.saved.unsaved, { timeout: 20_000 });
  if (state === "elsewhere") await expect(page.getByTestId("attempt-says")).toContainText(words.elsewhere.title, { timeout: 20_000 });
  if (state === "submit") {
    await paper.getByRole("button", { name: words.submit.button }).click();
    await expect(page.getByTestId("submit-window")).toBeVisible();
    await animationsOver(page);
  }
  if (state === "choice" || state === "last" || state === "essay") await page.evaluate(() => window.scrollTo(0, 0));
}
