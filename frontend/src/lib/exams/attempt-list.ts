import type { AttemptRow } from "../api/admin-attempts";
import { strings } from "../strings";

/** The list of the attempts of an exam in the panel, without its page (spec 007, D23). */

const words = strings.attemptList;

export type AttemptFilter = keyof typeof words.filters;
export const attemptFilters = Object.keys(words.filters) as AttemptFilter[];

export type AttemptView = { state: AttemptFilter; page: number };
type Query = Record<string, string | string[] | undefined>;

export function attemptView({ state, page }: Query): AttemptView {
  const number = typeof page === "string" && /^[1-9]\d{0,4}$/.test(page) ? Number(page) : 1;
  return { state: attemptFilters.find((filter) => filter === state) ?? "all", page: number };
}

/** The address of a part of the list. The whole list and its first page have the shortest one. */
export function attemptsHref(series: string, { state = "all", page = 1 }: Partial<AttemptView> = {}): string {
  const query = new URLSearchParams({ tab: "attempts" });
  if (state !== "all") query.set("state", state);
  if (page > 1) query.set("page", String(page));
  return `/admin/exams/${series}?${query}`;
}

export type StateTag = { text: string; tone: "category" | "ongoing" | "completed" | "failed" };

export function stateTag({ state, passed, reopened }: Pick<AttemptRow, "state" | "passed" | "reopened">): StateTag {
  const { states } = words;
  if (state === "running") return { text: states.running, tone: "category" };
  if (state === "waiting") return { text: reopened ? states.reopened : states.waiting, tone: "ongoing" };
  return passed ? { text: states.passed, tone: "completed" } : { text: states.failed, tone: "failed" };
}

/** «13 من 15 (86%)» of a released result, and null before that: no half of a number stands for the whole. */
export function resultOf({ points, total, percent }: Pick<AttemptRow, "points" | "total" | "percent">): string | null {
  return points === null || percent === null ? null : words.points(points, total, percent);
}

/** What became of the message about the result. */
export function messageOf(notice: string | null): string {
  return notice === null ? words.noMessage : (words.messages[notice] ?? words.noMessage);
}
