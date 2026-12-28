import { publicPath } from "./public-params";
import type { FoundQuestions, Search } from "./public-types";

export type Answered<T> = { kind: "found"; found: T } | { kind: "limited" } | { kind: "failed" };

/** The fewest letters that are searched for; the API gives nothing for fewer. */
export const SEARCH_MIN_LETTERS = 2;

/** The longest text the API searches for. */
export const SEARCH_MAX_LETTERS = 100;

/**
 * Searches from the browser, so that the limit counts one visitor and not the web server that everyone
 * shares (research R7 of spec 003). No cookie is sent: the site does not learn who searches for what.
 */
async function ask<T>(path: string, signal: AbortSignal): Promise<Answered<T>> {
  try {
    const response = await fetch(`/api/v1${path}`, { cache: "no-store", credentials: "omit", signal });
    if (response.status === 429) return { kind: "limited" };
    if (!response.ok) return { kind: "failed" };
    return { kind: "found", found: (await response.json()) as T };
  } catch {
    return { kind: "failed" };
  }
}

export function searchPublic(query: string, signal: AbortSignal): Promise<Answered<Search>> {
  return ask(publicPath(["search"], { q: query }), signal);
}

/** Searches the published answers, in one علم or, without one, in all. */
export function searchQuestions(query: string, category: string, signal: AbortSignal): Promise<Answered<FoundQuestions>> {
  return ask(publicPath(["public-questions", "search"], { q: query, category }), signal);
}
