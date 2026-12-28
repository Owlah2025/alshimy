import type { Paper } from "../api/attempts";

/**
 * What was typed into an attempt and the server has not confirmed, over a reload of the page (research R10). It stands in this
 * tab only: `localStorage` would leave an essay on a shared computer.
 */
const PREFIX = "alshimy.paper.v1.";

/** `as` is the holder that the page has asked for, until it knows that it got it. */
type Kept = { holder: string; answers: Record<string, string>; as?: string };

/** The storage of this tab. A browser that refuses it costs the reload, not the attempt. */
function inStorage<T>(read: (storage: Storage) => T): T | null {
  try {
    return read(window.sessionStorage);
  } catch {
    return null;
  }
}

const isText = (value: unknown): value is string => typeof value === "string";

function recall(id: string): Kept | null {
  const kept = inStorage((storage) => JSON.parse(storage.getItem(PREFIX + id) ?? "null") as unknown);
  if (typeof kept !== "object" || kept === null) return null;
  const { holder, answers, as } = kept as Record<string, unknown>;
  if (!isText(holder) || typeof answers !== "object" || answers === null || !Object.values(answers).every(isText)) return null;
  return { holder, answers: answers as Record<string, string>, ...(isText(as) ? { as } : {}) };
}

function put(id: string, kept: Kept | null): void {
  inStorage((storage) => (kept ? storage.setItem(PREFIX + id, JSON.stringify(kept)) : storage.removeItem(PREFIX + id)));
}

export function paperBox(id: string) {
  return {
    /** The texts under the holder they were typed under; null when the server has everything. */
    keep: (holder: string, answers: Record<string, string> | null) => put(id, answers && { holder, answers }),
  };
}

/** Nothing of an exam stays in this tab when the account leaves it (FR-015). */
export function forgetPapers(): void {
  inStorage((storage) => {
    const keys = Array.from({ length: storage.length }, (_, at) => storage.key(at));
    keys.forEach((key) => key?.startsWith(PREFIX) && storage.removeItem(key));
  });
}

type Ask = (id: string, page: { after: string | null; as: string | null }) => Promise<Paper>;
export type OpenedPaper = { paper: Paper; typed: Record<string, string> };

/**
 * Asks for the paper of an attempt, which takes it from every other page, and brings what this tab still knew when nobody had it
 * in between (contracts/attempts.md, "Taking over"). A question whose answer got lost is asked again with the same holder, or
 * the page would look like another one to the server, and its texts would be gone.
 */
export function createPaperOpener(ask: Ask, newHolder: () => string = () => crypto.randomUUID()): (id: string) => Promise<OpenedPaper> {
  const onTheirWay = new Map<string, Promise<OpenedPaper>>();
  async function open(id: string): Promise<OpenedPaper> {
    const kept = recall(id);
    const as = kept ? (kept.as ?? newHolder()) : null;
    if (kept && as) put(id, { ...kept, as });
    const paper = await ask(id, { after: kept?.holder ?? null, as });
    const typed = kept && paper.continues ? kept.answers : {};
    paperBox(id).keep(paper.holder, Object.keys(typed).length > 0 ? typed : null);
    return { paper, typed };
  }
  return (id) => {
    const asked = onTheirWay.get(id) ?? open(id).finally(() => onTheirWay.delete(id));
    onTheirWay.set(id, asked);
    return asked;
  };
}
