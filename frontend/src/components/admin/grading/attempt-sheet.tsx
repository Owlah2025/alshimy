"use client";

import * as React from "react";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { gradingApi, type WholeAttempt } from "@/lib/api/admin-attempts";
import { sumOf } from "@/lib/exams/marks";
import { since } from "@/lib/formatters/since";
import { isOvertaken } from "@/lib/questions/draft";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { useAction } from "../use-action";
import { useNow } from "../use-now";
import { CountedAnswers } from "./counted-answers";
import { DeleteAttempt } from "./delete-attempt";
import { EssaySheet } from "./essay-sheet";
import { useDesk } from "./grading-desk";
import { useMarks } from "./use-marks";

const words = strings.grading;

type Said = { tone: "note" | "bad" | "good"; text: string } | null;

const card = "rounded-lg border border-border bg-card px-[18px] py-4";

/** An attempt with its essays, to grade (AdminGrading artboard), and once it is released to read or to take back. */
export function AttemptSheet({ initial }: { initial: WholeAttempt }) {
  const desk = useDesk();
  const now = useNow(30_000);
  const [said, setSaid] = React.useState<Said>(null);
  const [asking, setAsking] = React.useState(false);
  const action = useAction();
  const heading = React.useRef<HTMLHeadingElement>(null);
  const { view, keeper } = useMarks(initial, (theirs) => {
    setSaid({ tone: "note", text: theirs.state === "graded" ? releasedBy(theirs, new Date()) : words.old });
    desk?.onChanged();
  });
  const { whole, marks, states, error } = view;
  const { id, state, student, auto } = whole;

  const onShow = desk?.onShow;
  React.useEffect(() => {
    if (onShow?.(id)) heading.current?.focus();
  }, [id, onShow]);

  // A mark that cannot be saved is lost with the page.
  const { setDirty, dialog } = useLeaveGuard(undefined, { links: true });
  const unsaved = Object.values(states).some((one) => one === "failed" || one === "refused");
  React.useEffect(() => setDirty(unsaved), [unsaved, setDirty]);

  const sum = sumOf(whole, marks);
  const graded = state === "graded";
  const essays = whole.questions.flatMap(({ question, mine }) => (question.kind === "essay" ? [{ question, mine }] : []));

  const release = () =>
    void action.run(async () => {
      setSaid(null);
      try {
        if (await keeper.release(sum.points)) desk?.onReleased(keeper.current().whole);
      } catch (failure) {
        setSaid({ tone: "bad", text: adminMessage(failure) });
      }
    });
  const reopen = () =>
    void action.run(async () => {
      setSaid(null);
      try {
        keeper.take(await gradingApi.reopen(id, whole.version));
        setSaid({ tone: "good", text: words.reopen.done });
        desk?.onChanged();
      } catch (failure) {
        if (isOvertaken(failure)) await keeper.refresh().catch(() => undefined);
        setSaid(isOvertaken(failure) ? { tone: "note", text: words.old } : { tone: "bad", text: adminMessage(failure) });
      }
      setAsking(false);
    });

  const ago = now && whole.submitted_at ? words.submitted(since(new Date(whole.submitted_at), now)) : null;
  return (
    <section aria-label={words.sheet} data-testid="attempt" data-state={state} className="flex flex-col gap-3.5">
      <div className={cn(card, "flex flex-wrap items-center justify-between gap-2.5")}>
        <div className="min-w-0">
          <h2 ref={heading} tabIndex={-1} className="scroll-mt-20 break-words font-body text-lg font-semibold text-heading focus:outline-none">
            {student.name}
          </h2>
          <p className="mt-0.5 break-words text-[13px] text-muted-foreground">
            {[whole.series.title, words.numberOf(whole.number, whole.attempts), ago].filter((fact) => fact !== null).join(" · ")}
          </p>
        </div>
        {auto && auto.of > 0 ? (
          <p className="rounded-md bg-badge-category px-2.5 py-1.5 text-[13px] text-badge-category-foreground">
            {words.autoLabel} <b className="font-bold">{words.of(auto.points, auto.of)}</b>
          </p>
        ) : null}
      </div>

      {whole.own ? (
        <p data-testid="own-attempt" className={cn(card, "text-small")}>
          {words.own}
        </p>
      ) : (
        <>
          {essays.map(({ question, mine }) => (
            <EssaySheet
              key={question.id}
              question={question}
              mine={mine}
              mark={marks[question.id]}
              state={states[question.id]}
              refusal={states[question.id] === "refused" ? adminMessage(error) : null}
              onChange={graded ? null : (change, ms) => keeper.change(question.id, change, ms)}
            />
          ))}
          <CountedAnswers questions={whole.questions} auto={auto} open={essays.length === 0} />
          <div className="sticky bottom-0 z-10 flex flex-col gap-2 pb-2">
            <Saying said={said} />
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-sh-navy-900 px-[18px] py-3.5 text-sh-ivory dark:border dark:border-on-navy-border">
              <div className="min-w-0" role="status">
                <p data-testid="sum" className="text-base font-semibold">
                  {sum.ready ? words.sum(sum.points, whole.total, sum.percent) : words.soFar(sum.points, whole.total)}
                </p>
                <p id="verdict" className="mt-0.5 text-[13px] text-sh-gold-300">
                  {sum.ready ? (graded ? words.shows : words.willShow)(sum.passed ? words.verdicts.passed : words.verdicts.failed) : words.chooseAll}
                </p>
              </div>
              {graded ? (
                essays.length > 0 ? (
                  <Button type="button" variant="secondary" className="border-on-navy-border text-[15px] text-white hover:bg-sh-navy-700" onClick={() => setAsking(true)}>
                    {words.reopen.button}
                  </Button>
                ) : null
              ) : (
                <Button
                  type="button"
                  variant="gold"
                  aria-disabled={!sum.ready || action.busy}
                  aria-describedby="verdict"
                  className="text-[15px] aria-disabled:cursor-not-allowed aria-disabled:bg-on-navy-border aria-disabled:hover:bg-on-navy-border aria-disabled:text-on-navy-muted"
                  onClick={() => (sum.ready ? release() : undefined)}
                >
                  {words.release}
                </Button>
              )}
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-x-3">
            <p className="min-w-0 flex-[1_1_240px] text-xs text-muted-foreground">{graded ? now && releasedBy(whole, now) : words.signed}</p>
            <DeleteAttempt whole={whole} />
          </div>
        </>
      )}
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={words.reopen.title}
        body={words.reopen.body}
        confirmLabel={words.reopen.button}
        cancelLabel={strings.content.cancel}
        tone="default"
        busy={action.busy}
        testID="reopen-window"
        onConfirm={reopen}
      />
      {dialog}
    </section>
  );
}

const releasedBy = ({ graded_by, graded_at }: WholeAttempt, now: Date) =>
  graded_at === null ? words.old : words.releasedBy(graded_by ?? words.someAdmin, since(new Date(graded_at), now));

const tones = {
  note: "bg-badge-ongoing text-badge-ongoing-foreground",
  bad: "bg-badge-youtube text-badge-youtube-foreground",
  good: "bg-badge-completed text-badge-completed-foreground",
};

/** Above the bar, so that it is seen from wherever the page stands. */
function Saying({ said }: { said: Said }) {
  return (
    <div role="status">
      {said ? (
        <p data-testid="said" className={cn("rounded-[10px] px-4 py-3 text-small font-medium", tones[said.tone])}>
          {said.text}
        </p>
      ) : null}
    </div>
  );
}
