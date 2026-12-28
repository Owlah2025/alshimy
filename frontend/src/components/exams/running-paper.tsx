"use client";

import * as React from "react";
import { Check, CloudOff, LoaderCircle } from "lucide-react";
import { PageMain } from "@/components/public/page-main";
import { Button } from "@/components/ui/button";
import { attemptsApi, type Paper } from "@/lib/api/attempts";
import type { PaperStore, PaperView as View } from "@/lib/exams/paper-store";
import { examHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { AttemptHeader } from "./attempt-header";
import { PaperView } from "./paper-view";
import { TimeLeft } from "./time-left";

const words = strings.attempt;

/** Where back leads from an attempt: to the exam's page, or to the account when the series is not public now. */
export const wayBack = (series: Paper["series"]) =>
  series.slug === null ? { back: "/me", backLabel: words.toAccount } : { back: examHref(series.slug), backLabel: words.back };

/** A running attempt (Exam artboard; D13): the paper, or why nothing can be answered here now. */
export function RunningPaper({ paper, store, moved, onTakeBack }: {
  paper: Paper;
  store: PaperStore;
  /** It came back with «كمّل هنا», so the focus goes along. */
  moved: boolean;
  onTakeBack: () => void;
}) {
  const view = React.useSyncExternalStore(store.subscribe, store.view, store.view);
  const seconds = React.useSyncExternalStore(store.subscribe, store.seconds, store.seconds);

  React.useEffect(() => {
    const seen = () => (document.visibilityState === "hidden" ? store.away() : store.back());
    window.addEventListener("online", store.back);
    window.addEventListener("pageshow", store.back);
    window.addEventListener("pagehide", store.away);
    // A closing browser waits for this one, and only half a second for the other.
    window.addEventListener("beforeunload", store.away);
    document.addEventListener("visibilitychange", seen);
    return () => {
      window.removeEventListener("online", store.back);
      window.removeEventListener("pageshow", store.back);
      window.removeEventListener("pagehide", store.away);
      window.removeEventListener("beforeunload", store.away);
      document.removeEventListener("visibilitychange", seen);
    };
  }, [store]);

  return (
    <>
      <AttemptHeader {...wayBack(paper.series)} title={strings.exams.heading(paper.series.title)}>
        {view.phase === "elsewhere" ? null : <TimeLeft seconds={seconds} />}
      </AttemptHeader>
      <PageMain className="pt-4 lg:max-w-[768px] lg:pt-6">
        {view.phase === "elsewhere" ? (
          <Said title={words.elsewhere.title}>
            <Button type="button" className="mt-4" onClick={onTakeBack}>
              {words.elsewhere.here}
            </Button>
          </Said>
        ) : view.phase === "ending" ? (
          <Said title={view.late ? words.end.late : words.end.going} />
        ) : view.phase === "open" ? (
          <PaperView
            questions={paper.questions}
            answers={view.answers}
            takesFocus={moved}
            saved={<Saved saved={view.saved} />}
            onAnswer={store.answer}
            onTurn={store.turn}
            onSubmit={store.submit}
          />
        ) : (
          <Said title={view.saved === "unsaved" ? words.submit.failing : words.submit.going} />
        )}
      </PageMain>
    </>
  );
}

/** One sentence in the place of the paper. What was on the page is covered. It takes the focus, or that would be nowhere; `quiet` where nothing was. */
export function Said({ title, quiet = false, children }: { title: string; quiet?: boolean; children?: React.ReactNode }) {
  const sentence = React.useRef<HTMLHeadingElement>(null);
  React.useEffect(() => {
    if (!quiet) sentence.current?.focus();
  }, [title, quiet]);
  return (
    <div className="mx-auto max-w-md px-2 py-14 text-center" data-testid="attempt-says">
      <h2 ref={sentence} tabIndex={-1} className="font-body text-lg font-semibold leading-[1.7] text-heading focus:outline-none">
        {title}
      </h2>
      {children}
    </div>
  );
}

const signs = { saved: Check, saving: LoaderCircle, unsaved: CloudOff };

/** Whether the server has what stands on the page. Read aloud only when it does not get it. */
function Saved({ saved }: { saved: View["saved"] }) {
  const Sign = signs[saved];
  return (
    <div className="mt-3 min-h-[22px] text-[13px]" data-testid="paper-saved">
      <p role="status" className={saved === "unsaved" ? "flex items-start gap-1.5 font-semibold text-destructive" : "sr-only"}>
        {saved === "unsaved" ? (
          <>
            <Sign className="mt-0.5 size-4 shrink-0" strokeWidth={2} aria-hidden />
            {words.saved.unsaved}
          </>
        ) : null}
      </p>
      {saved === "unsaved" ? null : (
        <p className="flex items-center gap-1.5 text-muted-foreground">
          <Sign className="size-4 shrink-0" strokeWidth={2} aria-hidden />
          {words.saved[saved]}
        </p>
      )}
    </div>
  );
}

export const sendOf = (id: string) => ({
  store: (sheet: Parameters<typeof attemptsApi.store>[1], away: boolean) => attemptsApi.store(id, sheet, away),
  submit: (sheet: Parameters<typeof attemptsApi.submit>[1]) => attemptsApi.submit(id, sheet),
});
