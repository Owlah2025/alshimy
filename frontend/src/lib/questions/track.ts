import type { LinkedLesson } from "../api/public-types";
import type { Channel, Tracked } from "../api/questions";
import { countOf } from "../formatters/count";
import { formatLessonDate } from "../formatters/lesson-date";
import { todayInCairo } from "../formatters/relative-day";
import { formatDuration } from "../formatters/size";
import { lectureHref, lessonHref } from "../public-links";
import { strings } from "../strings";

const words = strings.public.track;

/** The three steps of the Track artboard. */
export const STEPS = 3;

/** Whether this could be a private link at all. Another text cannot stand in a header, where the link is sent. */
export function isTrackToken(text: string | undefined): text is string {
  return text !== undefined && /^[\w-]+$/.test(text);
}

/**
 * «سؤالك وصل» (D2): after sending, the address has `#left=` with what is left of the day. It stays there for a
 * reload, so the number is said only on that day, and nothing of it once the question is answered or closed.
 */
export function arrivedWith(hash: string, { status, received_at }: Tracked, now: Date): { left: string | null } | null {
  const left = /^#left=(\d+)$/.exec(hash)?.[1];
  if (left === undefined || status === "answered" || status === "closed") return null;
  const sameDay = todayInCairo(new Date(received_at)) === todayInCairo(now);
  return { left: sameDay && Number(left) > 0 ? countOf(Number(left), "question") : null };
}

/** The day of a moment in Cairo, with its year when that is another one. */
export function dayOf(moment: string, now: Date): string {
  return formatLessonDate(todayInCairo(new Date(moment)), todayInCairo(now));
}

/** How many of the steps are behind the question. The last one of a closed question has another name. */
export function reachedSteps(status: Tracked["status"]): number {
  return { received: 1, in_progress: 2, answered: STEPS, closed: STEPS }[status];
}

const nameOf = (channel: Channel) => words.ways[channel];

/** Where the answer will arrive. Telegram has nobody to write to before Start was pressed. */
export function wayOfAnswer({ telegram }: Tracked): string {
  return nameOf(telegram?.linked ? "telegram" : "email");
}

/** Why there is no answer, or that it did not arrive. Null when the answer says everything itself. */
export function answerSentence(question: Tracked): string | null {
  const { status, close_reason, answer, delivery } = question;
  if (status === "closed" && close_reason) return words.closed[close_reason];
  if (!answer) return words.waiting(wayOfAnswer(question));
  return delivery?.state === "failed" ? words.failed(nameOf(delivery.channel)) : null;
}

/** The page of a linked lesson, and «سلسلة · من الدقيقة 12:40» below its title. */
export function lessonLink({ series, number, slug, at_sec }: LinkedLesson): { href: string; facts: string } {
  return {
    href: series ? lessonHref(series.slug, number ?? 1) : lectureHref(slug ?? ""),
    facts: [series?.title, at_sec === null ? null : words.fromMinute(formatDuration(at_sec))].filter(Boolean).join(" · "),
  };
}
