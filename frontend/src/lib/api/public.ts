import "server-only";

import { cache } from "react";
import { notFound } from "next/navigation";
import { apiOrigin } from "@/lib/identity/require-admin";
import type { Intake } from "./questions";
import { lessonNumberParam, publicPath, slugParam } from "./public-params";
import type {
  About,
  Category,
  CategoryCount,
  Home,
  Lecture,
  LectureList,
  Lesson,
  LessonNumber,
  LessonRow,
  PublicExam,
  PublicList,
  QuestionList,
  QuestionPage,
  Schedule,
  SeriesCard,
  SeriesHeader,
  SitemapPage,
} from "./public-types";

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

/** Everything on the front page. */
export async function readHome(): Promise<Home> {
  return (await publicRead("/home")) as Home;
}

/** The sheikh's biography, the line under his name and the mosque. */
export async function readAbout(): Promise<About> {
  return (await publicRead("/about")) as About;
}

/** Whether questions are taken now, and what the form says and offers. */
export async function readIntake(): Promise<Intake> {
  return (await publicRead("/ask")) as Intake;
}

/** One page of the published answers, the newest first. */
export async function readQuestions(query: { category: string; page: number }): Promise<QuestionList> {
  return (await publicRead(publicPath(["public-questions"], query))) as QuestionList;
}

/** One published question. One that was taken back is not found, like one that never was. */
export async function readQuestion(number: number): Promise<QuestionPage> {
  return (await publicRead(publicPath(["public-questions", number]))) as QuestionPage;
}

/** Every page of public content, for search engines. */
export async function readSitemap(): Promise<SitemapPage[]> {
  return ((await publicRead("/sitemap")) as { data: SitemapPage[] }).data;
}

/** The weekly lessons at the mosque. */
export async function readSchedule(): Promise<Schedule> {
  return (await publicRead("/schedule")) as Schedule;
}

/** The علوم that have public content. */
export async function readCategories(): Promise<CategoryCount[]> {
  return ((await publicRead("/categories")) as { data: CategoryCount[] }).data;
}

/** One علم; one without public content is not found. */
export async function readCategory(slug: string): Promise<Category> {
  return (await publicRead(publicPath(["categories", orNotFound(slugParam(slug))]))) as Category;
}

export async function readLectures(query: { type: string; category: string; page: number }): Promise<LectureList> {
  return (await publicRead(publicPath(["lectures"], query))) as LectureList;
}

export async function readLecture(slug: string): Promise<Lecture> {
  return (await publicRead(publicPath(["lectures", orNotFound(slugParam(slug))]))) as Lecture;
}

export async function readSeriesList(query: {
  category: string;
  status: string;
  sort: string;
  page: number;
}): Promise<PublicList<SeriesCard>> {
  return (await publicRead(publicPath(["series"], query))) as PublicList<SeriesCard>;
}

export async function readSeries(slug: string): Promise<SeriesHeader> {
  return (await publicRead(publicPath(["series", orNotFound(slugParam(slug))]))) as SeriesHeader;
}

/** The numbers of all public lessons of a series, in their order. */
export async function readLessonNumbers(slug: string): Promise<LessonNumber[]> {
  return ((await publicRead(publicPath(["series", orNotFound(slugParam(slug)), "index"]))) as { data: LessonNumber[] }).data;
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

/** The exams that are open now. */
export async function readExams(): Promise<PublicExam[]> {
  return ((await publicRead("/exams")) as { data: PublicExam[] }).data;
}

/** The exam of a series; one that is not published is not found. */
export async function readExam(slug: string): Promise<PublicExam> {
  return (await publicRead(publicPath(["exams", orNotFound(slugParam(slug))]))) as PublicExam;
}
