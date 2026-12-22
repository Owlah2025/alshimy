import { publicPath } from "./public-params";
import type { Search } from "./public-types";

export type SearchAnswer = { kind: "found"; search: Search } | { kind: "limited" } | { kind: "failed" };

/** The fewest letters that are searched for; the API gives nothing for fewer. */
export const SEARCH_MIN_LETTERS = 2;

/**
 * Searches the public content from the browser, so that the limit counts one visitor and not the web
 * server that everyone shares (research R7 of spec 003). No cookie is sent: the site does not learn who
 * searches for what.
 */
export async function searchPublic(query: string, signal: AbortSignal): Promise<SearchAnswer> {
  try {
    const response = await fetch(`/api/v1${publicPath(["search"], { q: query })}`, { cache: "no-store", credentials: "omit", signal });
    if (response.status === 429) return { kind: "limited" };
    if (!response.ok) return { kind: "failed" };
    return { kind: "found", search: (await response.json()) as Search };
  } catch {
    return { kind: "failed" };
  }
}
