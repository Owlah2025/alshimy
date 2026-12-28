import { expect, type Page } from "@playwright/test";
import type { Activity, Board, Services } from "../src/lib/api/dashboard";

/** What the API says for «الرئيسية» of the panel, invented: no provider is asked, and nothing of it is stored (006, US9). */

const LESSON = "/admin/series/s?lesson=l";
/** Not the name of the seeded admin, so a page that greets this one shows these numbers. */
const READER = "قارئ تجريبي";

/** Half a minute more: the page may have looked at its clock a moment before the test did, and «يومين» would be «يوم». */
const longAgo = (now: Date) => (minutes: number) => new Date(now.getTime() - minutes * 60_000 - 30_000).toISOString();

/** A day as the artboard draws it: answers wait, a film failed and the emails are near their limit. `now` is the page's clock. */
export function fullBoard(now: Date): Board {
  const ago = longAgo(now);
  const happened = (minutes: number, kind: Activity["kind"], rest: Partial<Activity> = {}): Activity => ({
    at: ago(minutes),
    kind,
    by: null,
    text: null,
    link: null,
    ...rest,
  });
  return {
    admin: READER,
    live: null,
    hero: { title: "سلسلة تجريبية" },
    attention: {
      questions: 5,
      to_publish: 3,
      failed_deliveries: 1,
      lessons: 2,
      grading: 4,
      oldest_question_at: ago(2 * 24 * 60),
      oldest_grading_at: ago(3 * 24 * 60),
      guessed: [],
      lessons_why: { marked: 1, lectures: 0, missing: 0, films: 1 },
    },
    week: { plays: 2340, plays_before: 2089, questions_answered: 21, questions_received: 26, accounts: 38, accounts_before: 33, exams_submitted: 12, exams_passed: 9 },
    activity: [
      happened(20, "question_received", { link: "/admin/questions/q" }),
      happened(60, "lesson_from_youtube", { text: "درس تجريبي من القناة", link: LESSON }),
      happened(3 * 60, "question_answered", { by: "أدمن تجريبي", link: "/admin/questions/q" }),
      happened(24 * 60, "film_failed", { text: "درس تجريبي 4", link: LESSON }),
      happened(26 * 60, "deleted", { by: "أدمن تجريبي", text: "درس تجريبي مكرر" }),
      happened(2 * 24 * 60, "question_published", { by: "أدمن تجريبي", link: "/admin/questions/q" }),
    ],
    services: {
      youtube: { state: "ok", used: 1820, limit: 10_000, checked_at: ago(1), problem: null },
      email: { state: "warn", sent: 84, limit: 100, waiting: 0, full: false },
      telegram: { state: "ok", waiting: 0, since: null, checked_at: ago(3) },
      storage: { state: "ok", bytes: 86e9, dollars: 1.14, checked_at: ago(6 * 60) },
      video: { state: "bad", failed: 1, link: LESSON, preparing: 1, waiting: 0 },
      backup: { state: "ok", at: ago(6 * 60) },
    },
  };
}

/** The first days of the site: nothing waits, nothing happened, and what Ahmed connects is not connected yet. */
export const QUIET_BOARD: Board = {
  admin: READER,
  live: null,
  hero: null,
  attention: {
    questions: 0,
    to_publish: 0,
    failed_deliveries: 0,
    lessons: 0,
    grading: 0,
    oldest_question_at: null,
    oldest_grading_at: null,
    guessed: [],
    lessons_why: { marked: 0, lectures: 0, missing: 0, films: 0 },
  },
  week: { plays: 0, plays_before: null, questions_answered: 0, questions_received: 0, accounts: 0, accounts_before: 0, exams_submitted: 0, exams_passed: 0 },
  activity: [],
  services: {
    youtube: { state: "off", used: 0, limit: 10_000, checked_at: null, problem: null },
    email: { state: "off", sent: 0, limit: 0, waiting: 0, full: false },
    telegram: { state: "off", waiting: 0, since: null, checked_at: null },
    storage: { state: "off", bytes: 0, dollars: 0, checked_at: null },
    video: { state: "ok", failed: 0, link: null, preparing: 0, waiting: 0 },
    backup: { state: "off", at: null },
  },
};

/** Every service with its worst state. */
export function faultyServices(now: Date): Services {
  const ago = longAgo(now);
  return {
    youtube: { state: "bad", used: 10_000, limit: 10_000, checked_at: ago(45), problem: "quota" },
    email: { state: "bad", sent: 100, limit: 100, waiting: 3, full: true },
    telegram: { state: "bad", waiting: 2, since: ago(12), checked_at: ago(2) },
    storage: { state: "warn", bytes: 86e9, dollars: 1.14, checked_at: ago(3 * 24 * 60) },
    video: { state: "bad", failed: 2, link: LESSON, preparing: 0, waiting: 4 },
    backup: { state: "bad", at: ago(3 * 24 * 60) },
  };
}

/** The numbers of an open page change to these: it asks at once when it is looked at again, and the answer comes from here. */
export async function showBoard(page: Page, board: Board): Promise<void> {
  await page.unroute("**/api/v1/admin/dashboard");
  await page.route("**/api/v1/admin/dashboard", (route) => route.fulfill({ json: board }));
  // Looked at once more when the page was not ready to hear it.
  await expect(async () => {
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
    await expect(page.getByRole("heading", { level: 1 })).toContainText(board.admin, { timeout: 1_000 });
  }).toPass();
}
