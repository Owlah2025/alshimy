import type { Finding, Question, Wording } from "../api/admin-questions";
import { ProblemError } from "../api/problem";
import { strings } from "../strings";
import { plainText } from "./form";

const words = strings.desk.publish;

const MIN_TITLE = 5;
const MAX_TITLE = 150;
const MAX_BODY = 1500;

/** The wording as the fields have it. `category` is undefined while nobody chose one here: then it is the question's. */
export type WordingFields = { title: string; body: string; category: string | null | undefined };

export function wordingOf({ publication }: Pick<Question, "publication">): WordingFields {
  return { title: publication?.title ?? "", body: publication?.body ?? "", category: undefined };
}

export function wordingToSend({ title, body, category }: WordingFields, question: Pick<Question, "category">): Wording {
  return { title, body, category_id: category === undefined ? (question.category?.id ?? null) : category };
}

const oneLine = (title: string) => plainText(title).replace(/\s+/g, " ");

/** Whether the question is on the site with exactly these words: then a press whose answer got lost did it. */
export function isPublishedAs({ published, publication, category }: Pick<Question, "published" | "publication" | "category">, wording: Wording): boolean {
  return (
    published &&
    publication !== null &&
    publication.title === oneLine(wording.title) &&
    publication.body === plainText(wording.body) &&
    (category?.id ?? null) === wording.category_id
  );
}

export type WordingErrors = Partial<Record<"title" | "body" | "reviewed", string>>;

/** What stands in the way of publishing, as the server counts it. */
export function wordingErrors({ title, body }: WordingFields, reviewed: boolean): WordingErrors {
  const letters = [...oneLine(title)].length;
  return {
    ...(letters === 0 ? { title: words.titleMissing } : letters < MIN_TITLE ? { title: words.titleShort } : letters > MAX_TITLE ? { title: words.titleLong } : {}),
    ...([...plainText(body)].length > MAX_BODY ? { body: words.bodyLong } : {}),
    ...(reviewed ? {} : { reviewed: words.reviewedMissing }),
  };
}

/** The places that the server named, or null when it refused for another reason. */
export function findingsOf(error: unknown): Finding[] | null {
  if (!(error instanceof ProblemError) || error.problem.code !== "PERSONAL_DETAILS_FOUND") return null;
  return error.problem.findings ?? [];
}

const same = (a: Finding, b: Finding) => a.where === b.where && a.kind === b.kind && a.text === b.text;

/** What the admin sees after a refusal: the places shown before and the new ones, each once. */
export function allFindings(shown: Finding[], found: Finding[]): Finding[] {
  return [...shown, ...found.filter((one) => !shown.some((other) => same(one, other)))];
}

/** One place as a whole word: «علي» is not taken out of «عليه». */
const wholeWord = (text: string) =>
  new RegExp(`(?<![\\p{L}\\p{M}\\p{N}])${text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}(?![\\p{L}\\p{M}\\p{N}])`, "gu");

/** The places that are still there. Those of the answer are, until the answer is another one. */
export function standing(findings: Finding[], fields: Pick<WordingFields, "title" | "body">): Finding[] {
  return findings.filter(({ where, text }) => where === "answer" || wholeWord(text).test(fields[where]));
}

/** The text without what was found, wherever it stands in it. Lines stay lines. */
export function withoutFinding(text: string, found: string): string {
  return text
    .replace(wholeWord(found), "")
    .replace(/[^\S\n]{2,}/g, " ")
    .replace(/[^\S\n]+([؟?!.,،؛:]|\n|$)/g, "$1")
    .replace(/(^|\n)[^\S\n]+/g, "$1");
}
