import { ProblemError } from "../api/problem";
import type { Channel, Receipt } from "../api/questions";
import { humanCheckMessage } from "../identity/human-check";
import { asciiEmail, trimEmail, validEmail } from "../identity/validation";
import { strings } from "../strings";

const words = strings.public.ask;

/** The limits of `backend/internal/questions`, which decides. */
export const QUESTION_MAX = 1500;
const QUESTION_MIN = 15;
const NAME_MAX = 80;
const EMAIL_MAX = 254;

/** So many days after a question was answered or closed its asker is forgotten. «الخصوصية» says it. */
export const DETAILS_DAYS = 180;

/** Similar questions are looked for from this many characters, and with no more than these (FR-005). */
const SIMILAR_MIN = 10;
const SIMILAR_MAX = 300;

export type AskFields = { email: string; name: string; category: string; body: string; channel: Channel };
export type WrongFields = Partial<Record<"email" | "name" | "category" | "body", string>>;

/** What is kept of a text: without control characters, direction marks and other marks that nobody sees. */
export function plainText(text: string): string {
  return text
    .replace(/\r\n|[\r\u2028\u2029]/g, "\n")
    .replace(/\t/g, " ")
    .replace(/[^\P{C}\n]/gu, "")
    .trim();
}

/** The characters of a question, as the server counts them. */
export function questionLength(text: string): number {
  return Array.from(plainText(text)).length;
}

/** What is sent to look for similar questions, or null while there is too little. */
export function similarText(text: string): string | null {
  const characters = Array.from(plainText(text)).slice(0, SIMILAR_MAX);
  return characters.length < SIMILAR_MIN ? null : characters.join("");
}

export function wrongFields(fields: AskFields): WrongFields {
  const wrong: WrongFields = {};
  const email = trimEmail(fields.email);
  if (email === "") wrong.email = words.wrong.noEmail;
  else if (!asciiEmail(email) || !validEmail(email) || email.length > EMAIL_MAX) wrong.email = words.wrong.email;
  if (questionLength(fields.name) > NAME_MAX) wrong.name = words.wrong.name;
  const length = questionLength(fields.body);
  if (length < QUESTION_MIN) wrong.body = words.wrong.short;
  else if (length > QUESTION_MAX) wrong.body = words.wrong.long;
  return wrong;
}

/** The id under which one filled form is sent. */
export type Press = { id: string; content: string };

/**
 * The same form sent again keeps its id, so a question whose answer was lost on the way is not stored twice
 * (FR-004). After any change it is another question.
 */
export function pressOf(last: Press | null, fields: AskFields, newID: () => string): Press {
  const content = JSON.stringify([fields.email, fields.name, fields.category, fields.body, fields.channel]);
  return last?.content === content ? last : { id: newID(), content };
}

/** Why a question was not taken. `closed` holds the admins' message, empty without one. */
export type Refusal = { closed: string } | { limit: number } | { fields: WrongFields } | { noTelegram: true } | { says: string };

export function refusalOf(error: unknown, dailyLimit: number): Refusal {
  const checked = humanCheckMessage(error);
  if (checked) return { says: checked };
  if (error instanceof ProblemError) {
    const { code, message, limit } = error.problem;
    if (code === "INTAKE_CLOSED") return { closed: message ?? "" };
    if (code === "QUESTION_LIMIT_EMAIL") return { limit: limit ?? dailyLimit };
    if (code === "QUESTION_LIMIT_NETWORK") return { says: words.network };
    if (code === "RATE_LIMITED") return { says: strings.auth.recover.limited };
    if (code === "VALIDATION_FAILED") return refusedFields(error);
  }
  return { says: strings.content.errors.connection };
}

function refusedFields({ problem }: ProblemError): Refusal {
  const fields: WrongFields = {};
  let telegram = true;
  for (const { pointer, code } of problem.errors ?? []) {
    if (pointer === "#/email") fields.email = code === "REQUIRED" ? words.wrong.noEmail : words.wrong.email;
    else if (pointer === "#/name") fields.name = words.wrong.name;
    else if (pointer === "#/category_id") fields.category = words.wrong.category;
    else if (pointer === "#/body") fields.body = code === "TOO_LONG" ? words.wrong.long : words.wrong.short;
    else if (pointer === "#/channel") telegram = false;
  }
  if (Object.keys(fields).length > 0) return { fields };
  return telegram ? { says: strings.content.errors.connection } : { noTelegram: true };
}

/** Where the asker goes. What stands after the # is sent to nobody. */
export function trackAddress({ track, left_today }: Receipt): string {
  return `/ask/track/${encodeURIComponent(track)}#left=${left_today}`;
}
