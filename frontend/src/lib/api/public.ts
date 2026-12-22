import "server-only";

import { cache } from "react";
import { notFound } from "next/navigation";
import { apiOrigin } from "@/lib/identity/require-admin";
import { lessonNumberParam, publicPath, slugParam } from "./public-params";
import type { Lesson, LessonRow, PublicList, SeriesHeader } from "./public-types";

/** How long a page waits for its content before it answers with the error state. */
const LIMIT_MS = 3_000;

/**
 * Reads public content while a page renders (`contracts/http-api.md` of spec 003). The answer is never
 * stored, so a record an admin hides is gone on the next load (FR-004); the title and the body of one
 * page share one read. A record that is missing or not public is the "not found" page with status 404,
 * and any other failure is thrown, for the error state with status 500 (research R4).
 *
 * No cookie is sent: what is public does not depend on who asks (FR-039).
 */
const publicRead = cache(async (path: string): Promise<unknown> => {
  const response = await fetch(`${apiOrigin()}/api/v1${path}`, {
    headers: { Accept: "application/json" },
    cache: "no-store",
    signal: AbortSignal.timeout(LIMIT_MS),
  });
  if (response.status === 404) notFound();
  if (!response.ok) throw new Error(`The API answered ${response.status} to a public page.`);
  return response.json();
});

/** The names of an address, as Next.js hands them to a page. A malformed one is an unknown one. */
function orNotFound<T>(value: T | null): T {
  return value ?? notFound();
}

export async function readSeries(slug: string): Promise<SeriesHeader> {
  return (await publicRead(publicPath(["series", orNotFound(slugParam(slug))]))) as SeriesHeader;
}

/** One page of a series' lessons: the page `page`, or the one that holds lesson `around`. */
export async function readLessons(
  slug: string,
  query: { order?: string; page?: number; around?: number },
): Promise<PublicList<LessonRow>> {
  return (await publicRead(publicPath(["series", orNotFound(slugParam(slug)), "lessons"], query))) as PublicList<LessonRow>;
}

export async function readLesson(slug: string, number: string): Promise<Lesson> {
  const path = publicPath(["series", orNotFound(slugParam(slug)), "lessons", orNotFound(lessonNumberParam(number))]);
  return (await publicRead(path)) as Lesson;
}
