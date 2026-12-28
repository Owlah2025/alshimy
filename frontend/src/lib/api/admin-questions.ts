import { adminRequest } from "./admin";
import { getPublic } from "./playback";
import type { LinkedLesson, Search } from "./public-types";
import type { Channel, Tracked } from "./questions";

/** The questions as an admin works on them (`specs/006-ask-the-sheikh/contracts/http-api.md`). */

export const inboxTabs = ["new", "drafts", "answered", "closed", "to_publish", "published"] as const;
export type InboxTab = (typeof inboxTabs)[number];

export type CloseReason = NonNullable<Tracked["close_reason"]>;
export const closeReasons = ["duplicate", "out_of_scope", "unclear"] as const satisfies readonly CloseReason[];

/** One question in the list. The asker's address is in no answer of the panel. */
export type QuestionRow = {
  id: string;
  version: number;
  code: string;
  excerpt: string;
  category: { id: string; name: string } | null;
  received_at: string;
  status: Tracked["status"];
  channel: Channel;
  telegram_linked: boolean;
  /** Who began the answer that is not sent yet. `self`: the admin who reads this. */
  drafting: { name: string; since: string; self: boolean } | null;
  voice: boolean;
  visibility: "private" | "publishable" | null;
  published: boolean;
  /** The last sending. */
  delivery: { channel: Channel; status: "waiting" | "sending" | "sent" | "failed"; reason: string | null } | null;
  close_reason: CloseReason | null;
};

export type Inbox = {
  data: QuestionRow[];
  total: number;
  page: number;
  page_size: number;
  counts: Record<InboxTab, number>;
};

export type Delivery = {
  channel: Channel;
  /** `cancelled`: the answer was changed before it went out. */
  status: "waiting" | "sending" | "sent" | "failed" | "cancelled";
  reason: string | null;
  created_at: string;
  sent_at: string | null;
  /** Only while it waits. */
  next_attempt_at: string | null;
};

/** The answer that is written, or that was sent. */
export type StoredAnswer = {
  text: string;
  voice: { id: string; duration_sec: number } | null;
  /** When it is not `public`, the asker does not see it. */
  lesson: (LinkedLesson & { item_id: string; public: boolean }) | null;
  visibility: "private" | "publishable";
  sent_at: string | null;
  sent_by: string | null;
  edited_at: string | null;
};

/** The question as everybody reads it. It stays when the question is taken back, and so does its number. */
export type Publication = {
  number: number | null;
  title: string;
  body: string;
  /** Null while it is not on the site. */
  published_at: string | null;
  published_by: string | null;
  /** Among the first on the front page. */
  featured: boolean;
};

/** A place that may say who asked. */
export type Finding = { where: "title" | "body" | "answer"; kind: "name" | "email" | "phone" | "link"; text: string };

export type Wording = { title: string; body: string; category_id: string | null };

/** A question with everything that an admin may see of it. */
export type Question = Omit<QuestionRow, "excerpt" | "voice" | "visibility" | "delivery"> & {
  question: string;
  /** What the asker wrote as theirs. */
  name: string | null;
  /** Nobody can get an answer any more: the address is gone (FR-037). */
  personal_deleted: boolean;
  answer: StoredAnswer | null;
  /** Null until it was published once. */
  publication: Publication | null;
  /** The last one first. */
  deliveries: Delivery[];
};

/** What the page sends as the answer of a question. */
export type AnswerInput = {
  text: string;
  voice_id: string | null;
  item_id: string | null;
  item_at_sec: number | null;
  visibility: "private" | "publishable";
};

/** What waits for an admin. `grading`: attempts whose essays wait for points (spec 007). */
export type Attention = { questions: number; to_publish: number; failed_deliveries: number; lessons: number; grading: number };

export type IntakeSwitch = { open: boolean; message: string };

export const questionsApi = {
  /** Over all tabs. The words go in a body: a private question is in no address (FR-039). */
  search: (q: string, category: string | null, page: number) =>
    adminRequest<Inbox>("POST", "/questions/search", { body: { q, category, page } }),
  /** All of them or none. */
  close: (questions: Pick<QuestionRow, "id" | "version">[], reason: CloseReason) =>
    adminRequest<void>("POST", "/questions/close", { body: { questions: questions.map(({ id, version }) => ({ id, version })), reason } }),
  read: (id: string) => adminRequest<Question>("GET", `/questions/${encodeURIComponent(id)}`),
  /** The questions that nobody has begun, the longest waiting first. */
  waiting: () => adminRequest<Inbox>("GET", "/questions?tab=new"),
  /** An empty answer throws the draft away. Closing the page does not stop a draft that is on its way. */
  saveDraft: (id: string, version: number, answer: AnswerInput) =>
    adminRequest<Question>("PUT", `/questions/${id}/draft`, { version, body: answer, keepalive: true }),
  send: (id: string, version: number, answer: AnswerInput) =>
    adminRequest<Question>("POST", `/questions/${id}/answer`, { version, body: answer }),
  /** The recording of the draft or of the answer, whole. */
  recording: async (id: string, signal: AbortSignal): Promise<Blob> => {
    const response = await fetch(`/api/v1/admin/questions/${id}/voice`, { cache: "no-store", credentials: "same-origin", signal });
    if (!response.ok) throw new Error(`The recording was refused with ${response.status}.`);
    return response.blob();
  },
  /** Corrects a sent answer; `resend` sends it to the asker once more. */
  correct: (id: string, version: number, answer: AnswerInput, resend: boolean) =>
    adminRequest<Question>("PATCH", `/questions/${id}/answer`, { version, body: { ...answer, resend } }),
  sendAgain: (id: string, version: number) => adminRequest<Question>("POST", `/questions/${id}/deliveries`, { version }),
  setCategory: (id: string, version: number, category: string | null) =>
    adminRequest<Question>("PUT", `/questions/${id}/category`, { version, body: { category_id: category } }),
  /** `despite`: the places that the admin read and lets stand. Another one refuses it. */
  publish: (id: string, version: number, wording: Wording, despite: Finding[]) =>
    adminRequest<Question>("PUT", `/questions/${id}/publication`, { version, body: { ...wording, reviewed: true, despite } }),
  takeBack: (id: string, version: number) => adminRequest<Question>("DELETE", `/questions/${id}/publication`, { version }),
  putFirst: (id: string, version: number, featured: boolean) =>
    adminRequest<Question>("PUT", `/questions/${id}/featured`, { version, body: { featured } }),
  /** For ever, with everything in it. */
  remove: (id: string, version: number) => adminRequest<void>("DELETE", `/questions/${id}`, { version }),
  reopen: (id: string, version: number) => adminRequest<Question>("POST", `/questions/${id}/reopen`, { version }),
  /** Public lessons, as a visitor finds them. Null when nobody answered. */
  lessons: async (words: string) => {
    const found = await getPublic<Search>(`/search?q=${encodeURIComponent(words)}`);
    return found === null || found === "gone" ? null : found.lessons.data;
  },
  setIntake: (intake: IntakeSwitch) => adminRequest<IntakeSwitch>("PUT", "/question-intake", { body: intake }),
  attention: () => adminRequest<Attention>("GET", "/attention"),
};
