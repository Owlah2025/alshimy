import { slugParam } from "../api/public-params";
import type { AnswerPart, PublicQuestion, QuestionLine } from "../api/public-types";
import { formatLessonDate } from "../formatters/lesson-date";
import { todayInCairo } from "../formatters/relative-day";
import { strings } from "../strings";

const { kinds, joined } = strings.public.answers;

/**
 * What stands behind `/qa/`: the number that a question has for ever, and the words of a title, maybe of an old one
 * (spec 006, research R11). Anything else is no address of a question.
 */
export function questionAddress(address: string): { number: number; words: string } | null {
  const [, number, words = ""] = /^([1-9][0-9]{0,8})(?:-(.*))?$/s.exec(slugParam(address) ?? "") ?? [];
  return number === undefined ? null : { number: Number(number), words };
}

/** «رد صوتي ورابط درس». */
export function kindOf(parts: readonly AnswerPart[]): string {
  return parts.map((part) => kinds[part]).join(joined);
}

/** «فقه · رد صوتي». */
export function lineFacts({ category, parts }: Pick<QuestionLine, "category" | "parts">): string {
  return [category?.name, kindOf(parts)].filter(Boolean).join(" · ");
}

/** «17 ديسمبر», with its year when that is not the year of `today`. */
export function answeredOn({ answered_at }: Pick<PublicQuestion, "answered_at">, today: string): string {
  return formatLessonDate(todayInCairo(new Date(answered_at)), today);
}

/** What a search engine and a shared link show of a question. */
export function aboutQuestion({ answer, title }: Pick<PublicQuestion, "answer" | "title">): string {
  return answer.text ?? title;
}
