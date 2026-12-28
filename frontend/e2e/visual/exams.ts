import { expect, type Page } from "@playwright/test";
import type { AttemptRow, AttemptRows, WholeAttempt } from "../../src/lib/api/admin-attempts";
import type { Exam, ExamGap } from "../../src/lib/api/admin-exams";
import type { StudentAccount, StudentLine } from "../../src/lib/api/admin-students";
import { strings } from "../../src/lib/strings";
import type { BUILD_STATES, GRADE_STATES, STUDENT_STATES } from "./pages";
import { animationsOver, goInside, writeOver } from "./steps";

/**
 * Exams, grading and students in the panel for the pictures (007, D18 to D25). They show the exam and the attempts of the
 * seeder. What a state needs beside them stands only in the answers that the browser gets, so nothing is stored.
 */

const words = strings.examBuilder;
const grading = strings.grading;
const students = strings.students;

const refusal = (status: number, code: string, rest: object = {}) => ({
  status,
  contentType: "application/problem+json",
  json: { type: "about:blank", title: "Refused", status, code, ...rest },
});

/** The objects inside the answer for a page that have all of these keys. */
function change<T extends object>(content: unknown, keys: string[], write: (found: T) => void): void {
  if (content === null || typeof content !== "object") return;
  if (keys.every((key) => key in content)) write(content as T);
  Object.values(content).forEach((inside) => change(inside, keys, write));
}

/** The builder. The seeded exam is published and has attempts. */
export async function openBuilder(page: Page, path: string, state: (typeof BUILD_STATES)[number]): Promise<void> {
  const changed = { changed: "structure", structure: "structure", wording: "wording" }[state as string] as Exam["changed"] | undefined;
  let first: string | null = null;
  await writeOver(page, /\/admin\/exams\/[^?]+\?.*_rsc=/, ['"settings":', '"questions":'], (content) =>
    change<Exam>(content, ["settings", "questions", "any_revealed"], (exam) => {
      first = exam.questions[0].id;
      if (changed) Object.assign(exam, { draft: true, changed, running: 3 });
      if (state === "missing") Object.assign(exam, { published: false, published_questions: null, draft: true, attempts: 0, settings: { ...exam.settings, duration_min: null, max_attempts: null } });
    }),
  );
  await page.route("**/api/v1/admin/exams/*/publication", (route) => {
    const missing: ExamGap[] = [
      { question: first, what: "right" },
      { question: null, what: "duration" },
      { question: null, what: "attempts" },
    ];
    return route.fulfill(refusal(422, "EXAM_INCOMPLETE", { missing }));
  });
  await goInside(page, "/admin/exams", path);
  const form = page.getByTestId("exam-question");
  await expect(form).toBeVisible();
  const press = (name: string) => page.getByRole("button", { name, exact: true }).click();
  // As the seeder has them: four of one kind, then the other two.
  const question = { "true-false": 4, essay: 6 }[state as string];
  if (question) {
    await page.getByTestId("exam-questions").getByRole("listitem").nth(question - 1).getByRole("button").click();
    await expect(form.getByRole("heading", { name: words.question.number(question) })).toBeFocused();
  }
  if (state === "missing") {
    await press(words.publish);
    await expect(page.getByTestId("exam-missing")).toBeFocused();
  }
  if (state === "structure" || state === "wording") await press(words.publishChanges);
  if (state === "close") await press(words.close);
  if (["structure", "wording", "close"].includes(state)) await expect(page.getByRole("dialog")).toBeVisible();
  if (state === "preview") {
    await press(strings.attempt.preview.open);
    await expect(page.getByTestId("exam-preview")).toBeVisible();
  }
  await animationsOver(page);
  if (question) await form.evaluate((element) => element.scrollIntoView({ block: "center" }));
  else await page.evaluate(() => window.scrollTo(0, 0));
}

const OTHER = "قارئ تجريبي";

/** Grading. An attempt that waits has one essay with an answer and an empty one. */
export async function openGrading(page: Page, path: string, state: (typeof GRADE_STATES)[number]): Promise<void> {
  if (state === "none") {
    const none: AttemptRows = { data: [], total: 0, page: 1, page_size: 50 };
    await page.route("**/api/v1/admin/grading?page=1", (route) => route.fulfill({ json: none }));
    await goInside(page, "/admin/exams", path);
    return expect(page.getByRole("heading", { level: 2, name: grading.empty })).toBeVisible();
  }

  let whole: WholeAttempt | null = null;
  let released = false;
  const read = async (id: string): Promise<WholeAttempt> => (whole ??= await page.evaluate((address) => fetch(address).then((answer) => answer.json()), `/api/v1/admin/attempts/${id}?picture`));
  await page.route("**/api/v1/admin/attempts/*/scores", async (route) => {
    const { question, points, comment } = route.request().postDataJSON() as { question: string; points: number | null; comment: string | null };
    const now = await read(path.split("/").pop()!);
    if (state === "overtaken") {
      whole = { ...now, version: now.version + 1, state: "graded", points: 7, percent: 46, passed: false, graded_by: OTHER, graded_at: "2026-12-18T06:59:00Z" };
      whole.questions = whole.questions.map((one, at) => (one.question.kind === "essay" ? { ...one, points: at === 5 ? 3 : 0 } : one));
      return route.fulfill(refusal(409, "EDIT_CONFLICT"));
    }
    whole = { ...now, version: now.version + 1, questions: now.questions.map((one) => (one.question.id === question ? { ...one, points, comment } : one)) };
    return route.fulfill({ json: whole });
  });
  await page.route(/\/api\/v1\/admin\/attempts\/[0-9a-f-]{36}$/, (route) =>
    whole && route.request().url().endsWith(whole.id) ? route.fulfill({ json: whole }) : route.continue(),
  );
  await page.route("**/api/v1/admin/attempts/*/release", (route) => {
    released = true;
    const { total } = route.request().postDataJSON() as { total: number };
    whole = { ...whole!, version: whole!.version + 1, state: "graded", points: total, percent: 86, passed: true, graded_by: "أدمن تجريبي", graded_at: "2026-12-18T07:00:00Z", notice: "waiting" };
    return route.fulfill({ json: whole });
  });
  await page.route("**/api/v1/admin/grading?page=1", async (route) => {
    const response = await route.fetch();
    const list = (await response.json()) as AttemptRows;
    const data = list.data.filter((row: AttemptRow) => !(released && row.id === whole?.id));
    await route.fulfill({ response, json: { ...list, data, total: data.length } });
  });
  await page.goto(path, { waitUntil: "networkidle" });
  if (state === "queue") return expect(page.getByTestId("queue")).toBeVisible();

  const attempt = page.getByTestId("attempt");
  await expect(attempt).toBeVisible();
  const press = (name: string) => attempt.getByRole("button", { name, exact: true }).click();
  const give = (essay: number, points: number) => page.getByTestId("essay").nth(essay - 1).getByRole("radio", { name: String(points), exact: true }).check();
  if (state === "ready" || state === "released") {
    await give(1, 5);
    await page.getByTestId("essay").first().getByLabel(grading.comment).fill("[تعليق المصحح]");
    await give(2, 4);
    await expect(page.getByTestId("essay").getByText(grading.states.saved, { exact: true })).toHaveCount(2);
  }
  if (state === "released") {
    await press(grading.release);
    await expect(page.getByTestId("released")).toBeVisible();
    await expect(attempt).toHaveAttribute("data-state", "waiting");
  }
  if (state === "overtaken") {
    await give(1, 5);
    await expect(page.getByTestId("said")).toContainText(OTHER);
  }
  if (state === "reopen") await press(grading.reopen.button);
  if (state === "delete") await press(grading.remove.button);
  if (state === "reopen" || state === "delete") await expect(page.getByRole("dialog")).toBeVisible();
  await animationsOver(page);
  await page.evaluate(() => window.scrollTo(0, 0));
}

const JOINED = "2026-12-05T10:00:00Z";
const LINES: StudentLine[] = [
  { name: "ليلى سعيد عمر", email: "graded@example.test", attempts: 3 },
  { name: "طارق حسن علي", email: "waiting@example.test", attempts: 1 },
  { name: "سمير فؤاد", email: "examinee-9@example.test", attempts: 0 },
  { name: "خالد سعيد عمر", email: "locked@example.test", attempts: 0, state: "suspended" as const },
].map((line, at) => ({ state: "active", id: `student-${at}`, version: 1, created_at: JOINED, ...line }));

/** «الطلاب»: the days on which the seeder made its accounts are not fixed. */
export async function showStudents(page: Page): Promise<void> {
  await page.route("**/api/v1/admin/students/search", (route) => route.fulfill({ json: { data: LINES, total: LINES.length, page: 1, page_size: 50 } }));
}

export async function openStudent(page: Page, path: string, state: (typeof STUDENT_STATES)[number]): Promise<void> {
  await writeOver(page, /\/admin\/students\/[^?]+\?.*_rsc=/, ['"created_at":'], (content) =>
    change<StudentAccount>(content, ["created_at", "name_locked"], (student) => {
      student.created_at = JOINED;
    }),
  );
  await page.route("**/api/v1/admin/students/*/suspension", (route) => route.fulfill(refusal(403, "RECENT_AUTHENTICATION_REQUIRED")));
  await goInside(page, "/admin/exams", path);
  await expect(page.getByTestId("student-account")).toBeVisible();
  if (state === "stop" || state === "password") {
    await page.getByRole("button", { name: students.suspend }).click();
    const window = page.getByTestId("student-window");
    if (state === "password") {
      await window.getByLabel(students.stop.reason).selectOption("other");
      await window.getByRole("button", { name: students.suspend }).click();
      await expect(window.getByLabel(students.again.label)).toBeFocused();
    } else await expect(window).toBeVisible();
  }
  if (state === "delete") {
    await page.getByRole("button", { name: students.remove.button }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
  }
  await animationsOver(page);
}
