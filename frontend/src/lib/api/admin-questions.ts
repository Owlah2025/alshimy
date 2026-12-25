import { adminRequest } from "./admin";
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

/** What the page sends as the answer of a question. */
export type AnswerInput = {
  text: string;
  voice_id: string | null;
  item_id: string | null;
  item_at_sec: number | null;
  visibility: "private" | "publishable";
};

/** What waits for an admin. */
export type Attention = { questions: number; to_publish: number; failed_deliveries: number; lessons: number };

export type IntakeSwitch = { open: boolean; message: string };

export const questionsApi = {
  /** Over all tabs. The words go in a body: a private question is in no address (FR-039). */
  search: (q: string, category: string | null, page: number) =>
    adminRequest<Inbox>("POST", "/questions/search", { body: { q, category, page } }),
  /** All of them or none. */
  close: (questions: Pick<QuestionRow, "id" | "version">[], reason: CloseReason) =>
    adminRequest<void>("POST", "/questions/close", { body: { questions: questions.map(({ id, version }) => ({ id, version })), reason } }),
  setIntake: (intake: IntakeSwitch) => adminRequest<IntakeSwitch>("PUT", "/question-intake", { body: intake }),
  attention: () => adminRequest<Attention>("GET", "/attention"),
};
