"use client";

import { ChevronRight } from "lucide-react";
import Link from "next/link";
import { useRouter, useSelectedLayoutSegment } from "next/navigation";
import * as React from "react";
import { EmptyState } from "@/components/common/empty-state";
import { gradingApi, type AttemptRow, type AttemptRows, type WholeAttempt } from "@/lib/api/admin-attempts";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { useAskAttention } from "../attention";
import { PageHeader } from "../page-header";
import { Pager } from "../pager";
import { useNow } from "../use-now";
import { QueueRow } from "./queue-row";

const words = strings.grading;

type Desk = {
  /** Which attempt stands beside the list. True when it took the place of another one, and should have the focus. */
  onShow: (id: string) => boolean;
  /** This admin released it: the list says so, and the next one opens. */
  onReleased: (whole: WholeAttempt) => void;
  /** It is another one than the list says. */
  onChanged: () => void;
};

const DeskContext = React.createContext<Desk | null>(null);

/** Null where an attempt stands without the list of what waits. */
export const useDesk = () => React.useContext(DeskContext);

/**
 * What waits for points, beside the attempt that is graded (AdminGrading artboard). On a phone the list has the page, and then
 * the attempt has it (D24). It stays while its attempts change, so what was just released stands in it as «اتصحح».
 */
export function GradingDesk({ initial, children }: { initial: AttemptRows; children: React.ReactNode }) {
  const router = useRouter();
  const alone = useSelectedLayoutSegment();
  const askAttention = useAskAttention();
  const now = useNow(30_000);
  const [list, setList] = React.useState(initial);
  const [done, setDone] = React.useState<AttemptRow[]>([]);
  const [shown, setShown] = React.useState(alone ?? initial.data[0]?.id ?? null);
  const last = React.useRef(shown);
  const [said, setSaid] = React.useState<string | null>(null);
  const saying = React.useRef<HTMLDivElement>(null);

  const asked = React.useRef(0);
  const load = React.useCallback(async (page: number) => {
    const turn = (asked.current += 1);
    const next = await gradingApi.waiting(page);
    if (turn === asked.current) setList(next);
    return next;
  }, []);
  // Other admins grade too: what waits is read again with every attempt that opens. The page has a list already when that fails.
  const page = list.page;
  React.useEffect(() => void load(page).catch(() => undefined), [alone, load, page]);

  const desk = React.useMemo<Desk>(
    () => ({
      onShow(id) {
        const moved = last.current !== null && last.current !== id;
        last.current = id;
        setShown(id);
        return moved;
      },
      onReleased(whole) {
        setDone((before) => [...before.filter(({ id }) => id !== whole.id), whole]);
        const verdict = whole.passed ? words.verdicts.passed : words.verdicts.failed;
        const sentence = words.released(whole.student.name, whole.points ?? 0, whole.total, verdict);
        setSaid(whole.notice === null ? sentence : `${sentence} ${words.onTelegram}`);
        askAttention();
        const next = (waiting: AttemptRow[]) => {
          const longest = waiting.find(({ own }) => !own);
          if (longest) router.push(`/admin/grading/${longest.id}`);
          // Nothing opens in its place: the sentence is above the page that was scrolled down to its bar.
          else saying.current?.scrollIntoView({ block: "center" });
        };
        void load(1).then(
          ({ data }) => next(data),
          () => next([]),
        );
      },
      onChanged() {
        setSaid(null);
        askAttention();
        void load(1).catch(() => undefined);
      },
    }),
    [askAttention, load, router],
  );

  // Released here and not taken back since.
  const released = done.filter(({ id }) => !list.data.some((row) => row.id === id));
  const rows = [...released, ...list.data].sort((a, b) => (a.submitted_at ?? "").localeCompare(b.submitted_at ?? ""));
  const nothing = rows.length === 0;
  return (
    <DeskContext.Provider value={desk}>
      <PageHeader title={words.title} subtitle={words.subtitle(list.total)} />
      <div ref={saying} role="status">
        {said ? (
          <p data-testid="released" className="mt-4 rounded-[10px] bg-badge-completed px-4 py-3 text-small font-medium text-badge-completed-foreground">
            {said}
          </p>
        ) : null}
      </div>
      {nothing && alone === null ? (
        <div className="mt-5">
          <EmptyState headingLevel={2} title={words.empty} />
        </div>
      ) : (
        <div className="mt-5 flex flex-wrap items-start gap-5">
          {nothing ? null : (
            <section aria-label={words.queue} className={cn("min-w-0 flex-[1_1_280px]", alone !== null && "hidden lg:block")}>
              <ul data-testid="queue" className="rounded-lg border border-border bg-card p-2">
                {rows.map((row) => (
                  <QueueRow key={row.id} row={row} now={now} on={row.id === shown} done={released.includes(row)} onChoose={() => setSaid(null)} />
                ))}
              </ul>
              <Pager page={page} pages={Math.ceil(list.total / list.page_size)} label={words.pages} onPage={(to) => void load(to).catch(() => undefined)} />
            </section>
          )}
          <div className={cn("min-w-0 flex-[999_1_520px]", alone === null && "hidden lg:block")}>
            <Link
              href="/admin/grading"
              className="mb-1 inline-flex min-h-11 items-center gap-1 text-small font-semibold text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:hidden"
            >
              <ChevronRight className="size-4" aria-hidden />
              {words.back}
            </Link>
            {children}
          </div>
        </div>
      )}
    </DeskContext.Provider>
  );
}
