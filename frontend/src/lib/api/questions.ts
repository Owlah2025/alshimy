import { postJSON } from "./http";
import type { Term } from "./public-types";

/** Questions, as `contracts/http-api.md` of spec 006 names them. */
export type Channel = "email" | "telegram";

/** What the page of the form needs. An empty text is null. */
export type Intake = {
  open: boolean;
  /** The admins' message, only while it is closed. */
  message: string | null;
  /** The sheikh's own introduction. */
  intro: string | null;
  daily_limit: number;
  telegram: boolean;
  /** The bot's name in links. */
  bot_name: string | null;
  categories: { id: string; name: string }[];
};

export type NewQuestion = {
  /** One for each filled form, so that the same press sent twice is one question. */
  request_id: string;
  email: string;
  name: string | null;
  category_id: string | null;
  body: string;
  channel: Channel;
};

/** `track` is the asker's private link. */
export type Receipt = { code: string; track: string; left_today: number };

export type SimilarQuestion = { number: number; slug: string; title: string; category: Term | null };

export function askQuestion(question: NewQuestion, humanCheck: string): Promise<Receipt> {
  return postJSON<Receipt>("/questions", question, humanCheck);
}

/** Published questions like this text. It goes in a body: an address is kept by programs on the way. */
export async function similarQuestions(text: string): Promise<SimilarQuestion[]> {
  return (await postJSON<{ questions: SimilarQuestion[] }>("/questions/similar", { text })).questions;
}

/** The page of a published question (research R11). */
export function questionPath({ number, slug }: { number: number; slug: string }): string {
  return `/qa/${number}-${encodeURIComponent(slug)}`;
}
