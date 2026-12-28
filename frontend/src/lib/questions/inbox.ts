import { inboxTabs, type InboxTab, type QuestionRow } from "../api/admin-questions";
import { strings } from "../strings";

const words = strings.inbox;

/** What the address of the inbox says. The searched words are not in it (FR-039). */
export type InboxView = { tab: InboxTab; category?: string; page: number };

export function inboxHref({ tab, category, page = 1 }: Omit<InboxView, "page"> & { page?: number }): string {
  const search = new URLSearchParams();
  if (tab !== "new") search.set("tab", tab);
  if (category) search.set("category", category);
  if (page > 1) search.set("page", String(page));
  return search.size > 0 ? `/admin/questions?${search}` : "/admin/questions";
}

export function inboxView(query: Record<string, string | string[] | undefined>): InboxView {
  const { tab, category, page } = query;
  return {
    tab: inboxTabs.find((name) => name === tab) ?? "new",
    category: typeof category === "string" && category !== "" ? category : undefined,
    page: typeof page === "string" && /^[1-9]\d{0,4}$/.test(page) ? Number(page) : 1,
  };
}

/** How the answer will reach the asker. */
export function wayOf({ channel, telegram_linked }: Pick<QuestionRow, "channel" | "telegram_linked">): string {
  if (channel === "email") return words.ways.email;
  return telegram_linked ? words.ways.connected : words.ways.notConnected;
}

/** What makes a question another one than its neighbours: somebody else is at it, or its answer did not arrive. */
export function notesOf({ drafting, delivery }: QuestionRow): { answering: string | null; failed: boolean } {
  return {
    answering: drafting && !drafting.self ? words.answering(drafting.name) : null,
    failed: delivery?.status === "failed",
  };
}

/** Only a question without an answer can be closed. */
export function closable({ status }: Pick<QuestionRow, "status">): boolean {
  return status === "received" || status === "in_progress";
}
