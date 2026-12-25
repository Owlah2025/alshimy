import type { AnswerInput, Delivery, Question, StoredAnswer } from "../api/admin-questions";
import type { Channel } from "../api/questions";
import { clockInCairo } from "../formatters/relative-day";
import { formatDuration } from "../formatters/size";
import { strings } from "../strings";
import { isOvertaken, isUnclear, sameAnswer, type StoredDraft } from "./draft";
import { minuteOf } from "./minute";
import { dayOf } from "./track";

const words = strings.desk;

/** A lesson as the fields hold it. The length is known of one that was just chosen. */
export type LinkedItem = { id: string; title: string; series: string | null; duration: number | null; public: boolean };

/** An answer as an admin has it before them: the minute is still what was typed. */
export type AnswerFields = {
  text: string;
  voice: StoredAnswer["voice"];
  lesson: LinkedItem | null;
  minute: string;
  visibility: AnswerInput["visibility"];
};

export function fieldsOf(answer: StoredAnswer | null): AnswerFields {
  if (answer === null) return { text: "", voice: null, lesson: null, minute: "", visibility: "private" };
  const { text, voice, lesson, visibility } = answer;
  return {
    text,
    voice,
    lesson: lesson && { id: lesson.item_id, title: lesson.title, series: lesson.series?.title ?? null, duration: null, public: lesson.public },
    minute: lesson === null || lesson.at_sec === null ? "" : formatDuration(lesson.at_sec),
    visibility,
  };
}

/** The second that the minute names, null without one, undefined for what is no time in this lesson. */
export const secondOf = ({ lesson, minute }: AnswerFields) => (lesson === null ? null : minuteOf(minute, lesson.duration));

/** What is sent. A minute that is not finished is left out of a draft; sending asks for it first. */
export function inputOf(fields: AnswerFields): AnswerInput {
  const { text, voice, lesson, visibility } = fields;
  return { text, voice_id: voice?.id ?? null, item_id: lesson?.id ?? null, item_at_sec: secondOf(fields) ?? null, visibility };
}

export const storedOf = ({ version, answer }: Question): StoredDraft => ({ version, answer: inputOf(fieldsOf(answer)) });

/** Which way an answer goes that is sent now (BR-Q7). `telegram`: the site sends answers there. */
export function nextWay({ channel, telegram_linked }: Pick<Question, "channel" | "telegram_linked">, telegram: boolean): Channel {
  return channel === "telegram" && telegram_linked && telegram ? "telegram" : "email";
}

/** The question as it is once this answer was sent. */
export const answered = (question: Question, answer: StoredAnswer): Question => ({ ...question, status: "answered", answer });

/** Where one sending stands, in one line. Null for one that another took the place of. */
export function deliveryLine({ channel, status, reason, sent_at, next_attempt_at }: Delivery, now: Date): { text: string; failed: boolean } | null {
  if (status === "cancelled") return null;
  if (status === "sent") {
    const text = words.sentBy[channel](sent_at === null ? "" : dayOf(sent_at, now));
    return { text: reason === "voice_refused" ? `${text}. ${words.voiceAsLink}` : text, failed: false };
  }
  const why = reason !== null && Object.hasOwn(words.reasons, reason) ? words.reasons[reason as keyof typeof words.reasons] : null;
  if (status === "failed") {
    const whole = reason === "chat_gone" || reason === "unclear";
    return { text: whole && why ? why : [words.failed, why].filter(Boolean).join(" "), failed: true };
  }
  if (status === "sending" || why === null) return { text: words.onItsWay, failed: false };
  const again = reason === "daily_limit" || next_attempt_at === null ? null : words.again(clockInCairo(new Date(next_attempt_at)));
  return { text: [why, again].filter(Boolean).join(" "), failed: false };
}

/** Whether the last sending has not ended. */
export function isOnItsWay({ deliveries }: Pick<Question, "deliveries">): boolean {
  return deliveries.length > 0 && (deliveries[0].status === "waiting" || deliveries[0].status === "sending");
}

/** The green strip after «إرسال الرد»: how far it is, and who can read it. */
export function sentence({ deliveries, answer }: Pick<Question, "deliveries" | "answer">): string {
  const last = deliveries.at(0);
  const far = last?.status === "sent" ? words.sent[last.channel] : words.onItsWay;
  return `${far} ${words.afterSending[answer?.visibility ?? "private"]}`;
}

/** Whether the other admin answered or closed the question, so that no other answer can take the place of theirs. */
export function theirsIsOver({ status }: Pick<Question, "status">): boolean {
  return status === "answered" || status === "closed";
}

/**
 * Sends an answer once. When no word comes back, or the question is said to be over, it looks whether exactly this answer
 * is there as a sent one: then it was this press, or the one before it, and no other admin.
 */
export async function sendOnce(answer: AnswerInput, send: () => Promise<Question>, read: () => Promise<Question>): Promise<Question> {
  try {
    return await send();
  } catch (error) {
    if (!isUnclear(error) && !isOvertaken(error)) throw error;
    const found = await read().catch(() => null);
    if (found?.status === "answered" && sameAnswer(storedOf(found).answer, answer)) return found;
    throw error;
  }
}
