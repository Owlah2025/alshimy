"use client";

import * as React from "react";
import Link from "next/link";
import { accountsNote, playsNote, todoCards, type PlaysNote } from "@/lib/admin/board";
import { readBoard, type Board } from "@/lib/api/dashboard";
import { wholeDayInCairo } from "@/lib/formatters/relative-day";
import { since } from "@/lib/formatters/since";
import { pollWhileVisible } from "@/lib/live/poll";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { useNow } from "../use-now";
import { ActivityList } from "./activity-list";
import { headingClass } from "./heading";
import { ServiceList } from "./service-list";
import { TodoCards } from "./todo-cards";

const words = strings.board;

/** How often an open board asks again, while it is seen. */
const EVERY_MS = 5 * 60_000;

/**
 * «الرئيسية» of the panel (AdminDashboard artboard; D17 to D19 of spec 006). The page brings the first numbers, and
 * `readMS` is when they were read: until the browser has its own clock, the times on the board count from there.
 */
export function BoardScreen({ initial, readMS, sheikh }: { initial: Board; readMS: number; sheikh: string }) {
  const [{ board, atMS }, setRead] = React.useState({ board: initial, atMS: readMS });
  const now = useNow(60_000) ?? new Date(readMS);
  React.useEffect(() => {
    // A page that the browser kept from before asks at once.
    const first = Math.min(EVERY_MS, Math.max(0, readMS + EVERY_MS - Date.now()));
    const ask = () => readBoard().then((fresh) => ({ board: fresh, atMS: Date.now() })).catch(() => undefined);
    return pollWhileVisible(EVERY_MS, first, ask, setRead);
  }, [readMS]);
  const stale = now.getTime() - atMS > 2 * EVERY_MS;

  return (
    <div className="flex flex-col gap-[22px]">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0">
          <h1 className="break-words text-h1 text-heading">{words.greeting(board.admin)}</h1>
          <p className="mt-0.5 text-small text-muted-foreground">{wholeDayInCairo(now)}</p>
        </div>
        <OnTheSite board={board} sheikh={sheikh} />
      </header>
      {board.attention.guessed.length > 0 ? (
        <p data-testid="board-guessed" className="rounded-[10px] bg-badge-youtube px-4 py-3 text-small font-medium text-badge-youtube-foreground">
          {words.guessed(board.attention.guessed)}
        </p>
      ) : null}
      <TodoCards cards={todoCards(board.attention, board.services.video.link, now)} />
      <div className="flex flex-wrap items-start gap-5">
        <div className="flex min-w-0 flex-[999_1_460px] flex-col gap-5">
          <LastWeek week={board.week} />
          <ActivityList activities={board.activity} now={now} />
        </div>
        <ServiceList services={board.services} now={now}>
          {stale ? words.stale(since(new Date(atMS), now)) : words.refresh}
        </ServiceList>
      </div>
    </div>
  );
}

/** What visitors see on the front page now. It leads to البث والإعلانات. */
function OnTheSite({ board: { live, hero }, sheikh }: { board: Board; sheikh: string }) {
  return (
    <Link
      href="/admin/live"
      data-testid="on-the-site"
      className={cn(
        "flex min-h-11 max-w-full items-center gap-2 rounded-pill px-3.5 py-1 text-small focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        live ? "bg-sh-live font-semibold text-white" : "border border-border bg-card text-nav-muted hover:border-sh-gold-500",
      )}
    >
      <span aria-hidden className={cn("size-2 shrink-0 rounded-full", live ? "bg-white" : "bg-muted-foreground/60")} />
      <span className="min-w-0 break-words">{live ? words.live(sheikh) : hero ? words.opensWith(hero.title) : words.notLive}</span>
    </Link>
  );
}

function LastWeek({ week }: { week: Board["week"] }) {
  const plays = playsNote(week);
  const received = week.questions_received.toLocaleString("en");
  return (
    <section aria-labelledby="board-week">
      <h2 id="board-week" className={cn(headingClass, "mb-2.5")}>
        {words.week}
      </h2>
      <dl data-testid="board-week" className="grid grid-cols-2 gap-px sm:grid-cols-4 overflow-hidden rounded-lg border border-border bg-border">
        <Fact label={words.plays} value={week.plays}>
          {plays === null ? null : <Change note={plays} />}
        </Fact>
        <Fact label={words.accounts} value={week.accounts}>
          <Change note={accountsNote(week)} />
        </Fact>
        <Fact label={words.answered} value={week.questions_answered}>
          {week.questions_answered > week.questions_received ? words.received(received) : words.ofReceived(received)}
        </Fact>
        <Fact label={words.exams} value={week.exams_submitted}>
          {week.exams_submitted === 0 ? null : words.passed(week.exams_passed)}
        </Fact>
      </dl>
    </section>
  );
}

function Change({ note: { change, text, better } }: { note: PlaysNote }) {
  return (
    <span className={better ? "text-badge-completed-foreground" : undefined}>
      {change === null ? null : <bdi dir="ltr">{change}</bdi>} {text}
    </span>
  );
}

function Fact({ label, value, children }: { label: string; value: number; children: React.ReactNode }) {
  return (
    <div className="bg-card px-4 py-3.5">
      <dt className="text-[13px] leading-[1.7] text-muted-foreground">{label}</dt>
      <dd>
        <span className="block text-[22px] font-semibold leading-[1.5] text-heading">{value.toLocaleString("en")}</span>
        <span className="block text-xs leading-[1.7] text-nav-muted">{children}</span>
      </dd>
    </div>
  );
}
