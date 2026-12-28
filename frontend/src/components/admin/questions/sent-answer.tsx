"use client";

import * as React from "react";
import { flushSync } from "react-dom";
import { Button } from "@/components/ui/button";
import { questionsApi, type Question, type StoredAnswer } from "@/lib/api/admin-questions";
import { deliveryLine, isOnItsWay, sentence } from "@/lib/questions/desk";
import { dayOf } from "@/lib/questions/track";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import type { NoticeValue } from "../notice";
import { useAction } from "../use-action";
import { AnswerView } from "./answer-view";
import { CorrectionForm } from "./correction-form";
import { NextQuestion } from "./next-question";
import { Publishing, unpublished } from "./publishing";

const words = strings.desk;

/** How often the page looks whether the answer is out, and how many times: an open page must not keep a session alive. */
const LOOK_EVERY_MS = 4_000;
const LOOKS = 30;

/** An answer that was sent (D15): how it went, the way to correct it, and the way to the public (D16). */
export function SentAnswer({
  question,
  answer,
  categories,
  now,
  justSent,
  change,
  onNews,
  onNotice,
  onDirty,
  onBegin,
}: {
  question: Question;
  answer: StoredAnswer;
  categories: { id: string; name: string }[];
  now: Date | null;
  /** Sent from this page, a moment ago. */
  justSent: boolean;
  change: (run: (version: number) => Promise<Question>) => Promise<Question>;
  /** The same question, with news of its sending. */
  onNews: (question: Question) => void;
  onNotice: (notice: NoticeValue) => void;
  onDirty: (dirty: boolean) => void;
  onBegin: (question: Question) => void;
}) {
  const [correcting, setCorrecting] = React.useState(false);
  /** Kept here, because correcting the answer takes the place of the form for publishing. */
  const [written, setWritten] = React.useState(() => unpublished(question));
  const { busy, run } = useAction();
  const strip = React.useRef<HTMLParagraphElement>(null);
  const correct = React.useRef<HTMLButtonElement>(null);

  // The button that was pressed is gone.
  React.useEffect(() => {
    if (justSent) strip.current?.focus();
  }, [justSent]);

  const { id, version } = question;
  const onItsWay = isOnItsWay(question);
  React.useEffect(() => {
    if (!onItsWay) return;
    let looks = 0;
    const timer = window.setInterval(() => {
      looks += 1;
      if (looks >= LOOKS) window.clearInterval(timer);
      void questionsApi.read(id).then(
        (found) => {
          // Another version is another admin's, and is asked about when this one changes something.
          if (found.version === version) onNews(found);
        },
        () => undefined,
      );
    }, LOOK_EVERY_MS);
    return () => window.clearInterval(timer);
  }, [id, version, onItsWay, onNews]);

  if (correcting) {
    return (
      <CorrectionForm
        question={question}
        answer={answer}
        change={change}
        onDirty={onDirty}
        onBegin={onBegin}
        onDone={(said) => {
          // The button has to be back before it can have the focus.
          flushSync(() => {
            setCorrecting(false);
            // The answer may be another one: it has to be read again, and what was found in it is not there any more.
            if (said) setWritten((before) => ({ ...before, reviewed: false, found: [] }));
            if (said) onNotice({ ok: said });
          });
          correct.current?.focus();
        }}
      />
    );
  }

  const today = now ?? new Date(answer.sent_at ?? question.received_at);
  const lines = question.deliveries.flatMap((delivery) => deliveryLine(delivery, today) ?? []);
  return (
    <>
      {justSent ? (
        <p ref={strip} tabIndex={-1} role="status" data-testid="sent" className="rounded-[10px] bg-badge-completed p-3 text-small leading-[1.7] text-badge-completed-foreground focus:outline-none">
          {sentence(question)}
        </p>
      ) : null}
      <section aria-label={words.answer} className="flex flex-col gap-2.5 border-t border-table-line pt-3.5">
        <p className="text-xs leading-[1.8] text-muted-foreground">
          {[
            answer.sent_at && answer.sent_by ? words.writtenBy(answer.sent_by, dayOf(answer.sent_at, today)) : null,
            words.visibilities[answer.visibility],
            answer.edited_at ? words.editedOn(dayOf(answer.edited_at, today)) : null,
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
        <AnswerView questionID={id} answer={answer} />
      </section>
      {lines.length > 0 ? (
        <ul aria-label={words.deliveries} data-testid="deliveries" className="flex flex-col gap-1 border-t border-table-line pt-3 text-small">
          {lines.map(({ text, failed }, at) => (
            <li key={question.deliveries.length - at} className={cn(failed ? "text-destructive" : "text-muted-foreground")}>
              {text}
            </li>
          ))}
        </ul>
      ) : null}
      {question.personal_deleted ? <p className="text-small text-muted-foreground">{words.personalGone}</p> : null}
      <div className="flex flex-wrap gap-2">
        <Button ref={correct} type="button" variant="secondary" size="sm" onClick={() => setCorrecting(true)}>
          {words.correct}
        </Button>
        {onItsWay || question.personal_deleted ? null : (
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={busy}
            onClick={() =>
              void run(async () => {
                onNotice(null);
                try {
                  await change((current) => questionsApi.sendAgain(id, current));
                  onNotice({ ok: words.sentAgain });
                } catch (error) {
                  onNotice({ error });
                }
              })
            }
          >
            {words.sendAgain}
          </Button>
        )}
      </div>
      {justSent ? <NextQuestion /> : null}
      {answer.visibility === "publishable" ? (
        <Publishing
          question={question}
          categories={categories}
          now={now}
          written={written}
          onWrite={setWritten}
          change={change}
          onCorrect={() => setCorrecting(true)}
          onNotice={onNotice}
          onDirty={onDirty}
        />
      ) : null}
    </>
  );
}
