"use client";

import * as React from "react";
import { questionsApi, type Attention } from "@/lib/api/admin-questions";
import { countOf } from "@/lib/formatters/count";
import { pollWhileVisible } from "@/lib/live/poll";
import { strings } from "@/lib/strings";

/** How often an open page of the panel asks again. The question does not keep the session open. */
const EVERY_MS = 60_000;

type Known = { numbers: Attention | null; ask: () => void };

const AttentionContext = React.createContext<Known>({ numbers: null, ask: () => undefined });

/** What waits for an admin, above every page of the panel, so the sidebar and its menu ask once. */
export function AttentionProvider({ children }: { children: React.ReactNode }) {
  const [numbers, setNumbers] = React.useState<Attention | null>(null);
  const [asked, setAsked] = React.useState(0);
  React.useEffect(() => pollWhileVisible(EVERY_MS, 0, () => questionsApi.attention().catch(() => undefined), setNumbers), [asked]);
  const ask = React.useCallback(() => setAsked((count) => count + 1), []);
  const known = React.useMemo(() => ({ numbers, ask }), [numbers, ask]);
  return <AttentionContext.Provider value={known}>{children}</AttentionContext.Provider>;
}

/** Asks for the numbers at once, after this admin changed what they count. */
export function useAskAttention(): () => void {
  return React.useContext(AttentionContext).ask;
}

/** The entries of the sidebar that have a number, and what a screen reader hears of it. */
const counted: Record<string, { of: "questions" | "grading"; says: (count: number) => string }> = {
  questions: { of: "questions", says: (count) => strings.inbox.waiting(countOf(count, "question")) },
  grading: { of: "grading", says: strings.grading.waiting },
};

/** The number beside an entry of the sidebar (AdminSidebar artboard); nothing while there is nothing to do. */
export function AttentionNumber({ section }: { section: string }) {
  const { numbers } = React.useContext(AttentionContext);
  const entry = Object.hasOwn(counted, section) ? counted[section] : null;
  const waiting = entry && numbers ? numbers[entry.of] : 0;
  if (!entry || waiting === 0) return null;
  return (
    <span data-testid={`waiting-${section}`} className="rounded-pill bg-sh-gold-500 px-[7px] text-xs font-semibold leading-[1.6] text-sh-navy-900">
      <span aria-hidden>{waiting}</span>
      <span className="sr-only">{entry.says(waiting)}</span>
    </span>
  );
}
