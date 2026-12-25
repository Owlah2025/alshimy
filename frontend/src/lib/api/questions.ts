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

/** A lesson or a lecture that an answer points to, from the second that was chosen. */
export type LinkedLesson = {
  title: string;
  series: { title: string; slug: string } | null;
  number: number | null;
  slug: string | null;
  at_sec: number | null;
};

/** A question as its private link shows it. It has neither the address nor the name. */
export type Tracked = {
  code: string;
  status: "received" | "in_progress" | "answered" | "closed";
  received_at: string;
  question: string;
  category: Term | null;
  channel: Channel;
  /** Null when the answer goes by email. `url` opens the bot, while pressing Start still does something. */
  telegram: { linked: boolean; url: string | null } | null;
  close_reason: "duplicate" | "out_of_scope" | "unclear" | null;
  answer: {
    answered_at: string;
    edited_at: string | null;
    text: string | null;
    voice: { duration_sec: number } | null;
    lesson: LinkedLesson | null;
    lesson_gone: boolean;
  } | null;
  delivery: { channel: Channel; state: "waiting" | "sent" | "failed" } | null;
};

export type SimilarQuestion = { number: number; slug: string; title: string; category: Term | null };

export function askQuestion(question: NewQuestion, humanCheck: string): Promise<Receipt> {
  return postJSON<Receipt>("/questions", question, humanCheck);
}

/** Published questions like this text. It goes in a body: an address is kept by programs on the way. */
export async function similarQuestions(text: string): Promise<SimilarQuestion[]> {
  return (await postJSON<{ questions: SimilarQuestion[] }>("/questions/similar", { text })).questions;
}

/** The private link goes in a header: an address is written down by programs on the way. No cookie is sent. */
function trackedFetch(path: string, token: string, signal?: AbortSignal): Promise<Response> {
  return fetch(`/api/v1/question-track${path}`, { cache: "no-store", credentials: "omit", headers: { "X-Tracking-Token": token }, signal });
}

/** What a private link shows: `"unknown"` when it opens nothing, null when nobody answered. */
export async function readTracked(token: string): Promise<Tracked | "unknown" | null> {
  try {
    const response = await trackedFetch("", token);
    // Read in every case: an answer that nobody reads keeps its connection.
    const body: unknown = await response.json();
    if (response.status === 404) return "unknown";
    return response.ok ? (body as Tracked) : null;
  } catch {
    return null;
  }
}

/** The recording of an answer, whole. */
export async function readRecording(token: string, signal: AbortSignal): Promise<Blob> {
  const response = await trackedFetch("/voice", token, signal);
  if (!response.ok) throw new Error(`The recording was refused with ${response.status}.`);
  return response.blob();
}

/** The page of a published question (research R11). */
export function questionPath({ number, slug }: { number: number; slug: string }): string {
  return `/qa/${number}-${encodeURIComponent(slug)}`;
}
