"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Textarea } from "@/components/ui/textarea";
import type { AskedQuestion } from "@/lib/api/attempts";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.attempt.paper;
const submitWords = strings.attempt.submit;

const isAnswered = (answer: string | undefined) => (answer ?? "").trim() !== "";

/**
 * The questions of an exam, one at a time (Exam artboard; D13). It knows nothing of the server: the page of an attempt gives it
 * the stored answers, and the preview of the builder a draft.
 */
export function PaperView({
  questions,
  answers,
  saved,
  busy = false,
  takesFocus = false,
  onAnswer,
  onTurn,
  onSubmit,
}: {
  questions: AskedQuestion[];
  answers: Readonly<Record<string, string>>;
  /** What stands under a question about storing it. */
  saved?: React.ReactNode;
  /** It is being handed in: nothing can be changed any more. */
  busy?: boolean;
  /** Whether the first question takes the focus as it appears. */
  takesFocus?: boolean;
  onAnswer: (id: string, value: string) => void;
  onTurn?: () => void;
  onSubmit: () => void;
}) {
  const [at, setAt] = React.useState(0);
  const [asking, setAsking] = React.useState(false);
  const heading = React.useRef<HTMLHeadingElement>(null);
  const question = questions[at];
  const last = at === questions.length - 1;
  const empty = questions.flatMap(({ id }, i) => (isAnswered(answers[id]) ? [] : [i + 1]));

  const go = (to: number) => {
    // The mark of the question that is open leads to it as well.
    if (to === at) return heading.current?.focus();
    onTurn?.();
    setAt(to);
  };
  const turned = React.useRef(takesFocus ? -1 : at);
  React.useEffect(() => {
    if (turned.current === at) return;
    turned.current = at;
    heading.current?.focus();
  }, [at]);

  const submit = (
    <Button type="button" variant="gold" disabled={busy} className="h-12 flex-1 text-[15px]" onClick={() => setAsking(true)}>
      {submitWords.button}
    </Button>
  );
  return (
    <section aria-label={words.at(at + 1, questions.length)} data-testid="paper">
      <div className="flex justify-between gap-3 text-[13px] text-muted-foreground">
        <span>{words.at(at + 1, questions.length)}</span>
        <span data-testid="paper-answered">{words.answered(questions.length - empty.length)}</span>
      </div>
      <Dots questions={questions} answers={answers} at={at} onGo={go} />
      {last ? null : (
        <div className="flex justify-end">
          <button
            type="button"
            disabled={busy}
            onClick={() => setAsking(true)}
            className="inline-flex min-h-11 items-center rounded-sm px-1 text-[13px] font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
          >
            {submitWords.button}
          </button>
        </div>
      )}
      <p className={cn("text-[13px] font-semibold text-badge-ongoing-foreground", last && "mt-[18px]")}>
        {words.kinds[question.kind]} · {words.points(question.points)}
      </p>
      <h2
        ref={heading}
        id="paper-question"
        tabIndex={-1}
        className="mt-1 scroll-mt-20 whitespace-pre-line break-words font-display text-2xl font-bold leading-[1.5] text-heading focus:outline-none"
      >
        {question.text}
      </h2>
      {question.kind === "essay" ? (
        <Essay key={question.id} question={question} value={answers[question.id] ?? ""} busy={busy} onChange={(value) => onAnswer(question.id, value)} />
      ) : (
        <Options key={question.id} question={question} value={answers[question.id] ?? ""} busy={busy} onChange={(value) => onAnswer(question.id, value)} />
      )}
      {saved}
      <div className="mt-4 flex gap-2.5">
        <Button type="button" variant="secondary" disabled={at === 0} className="h-12 border-input bg-card px-[18px] text-[15px] font-medium" onClick={() => go(at - 1)}>
          {words.before}
        </Button>
        {last ? (
          submit
        ) : (
          <Button type="button" className="h-12 flex-1 text-[15px]" onClick={() => go(at + 1)}>
            {words.next}
          </Button>
        )}
      </div>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={submitWords.title}
        body={empty.length === 0 ? submitWords.all : submitWords.empty(empty)}
        confirmLabel={submitWords.yes}
        cancelLabel={submitWords.no}
        tone="default"
        testID="submit-window"
        onConfirm={() => {
          setAsking(false);
          onSubmit();
        }}
      />
    </section>
  );
}

/**
 * The marks under the count, each a way to its question. As drawn for one row; many questions get lower rows, so that the
 * question itself stays on the first screen.
 */
function Dots({ questions, answers, at, onGo }: { questions: AskedQuestion[]; answers: Readonly<Record<string, string>>; at: number; onGo: (to: number) => void }) {
  const oneRow = questions.length <= 7;
  const columns = oneRow ? questions.length : questions.length <= 21 ? 7 : 10;
  return (
    <ol
      aria-label={words.questions}
      className={cn("grid gap-x-1.5", oneRow ? "-mb-3 -mt-[11px]" : "mt-0.5")}
      style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}
    >
      {questions.map(({ id }, i) => (
        <li key={id}>
          <button
            type="button"
            aria-label={words.dot(i + 1, isAnswered(answers[id]))}
            aria-current={i === at ? "step" : undefined}
            onClick={() => onGo(i)}
            className={cn("flex w-full items-center rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring", oneRow ? "h-11" : "h-6")}
          >
            <span
              aria-hidden
              className={cn(
                "h-1.5 w-full rounded-pill",
                i === at ? "bg-sh-gold-500" : isAnswered(answers[id]) ? "bg-sh-navy-700 dark:bg-sh-navy-50" : "bg-border",
              )}
            />
          </button>
        </li>
      ))}
    </ol>
  );
}

function Options({ question, value, busy, onChange }: { question: Extract<AskedQuestion, { kind: "choice" | "true_false" }>; value: string; busy: boolean; onChange: (value: string) => void }) {
  const options = question.kind === "choice" ? question.options : Object.entries(words.right).map(([id, text]) => ({ id, text }));
  return (
    <div role="radiogroup" aria-labelledby="paper-question" className="mt-4 flex flex-col gap-2.5">
      {options.map((option) => (
        <label
          key={option.id}
          className={cn(
            "relative flex min-h-[52px] items-center gap-3 rounded-[10px] border border-input bg-card px-3.5 py-2.5 text-base text-foreground",
            // One pixel more of border, one less of room: nothing moves when an answer is chosen.
            "has-[:checked]:border-2 has-[:checked]:border-primary has-[:checked]:bg-badge-category has-[:checked]:px-[13px] has-[:checked]:py-[9px]",
            "has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring has-[:focus-visible]:ring-offset-2 has-[:focus-visible]:ring-offset-background",
            busy ? "cursor-not-allowed" : "cursor-pointer",
          )}
        >
          <input
            type="radio"
            name={question.id}
            value={option.id}
            checked={value === option.id}
            disabled={busy}
            onChange={() => onChange(option.id)}
            className="peer absolute inset-0 size-full cursor-[inherit] opacity-0"
          />
          <span
            aria-hidden
            className="flex size-5 shrink-0 items-center justify-center rounded-full border-2 border-muted-foreground peer-checked:border-primary [&>span]:hidden peer-checked:[&>span]:block"
          >
            <span className="size-2.5 rounded-full bg-primary" />
          </span>
          <span className="min-w-0 break-words">{option.text}</span>
        </label>
      ))}
    </div>
  );
}

function Essay({ question, value, busy, onChange }: { question: Extract<AskedQuestion, { kind: "essay" }>; value: string; busy: boolean; onChange: (value: string) => void }) {
  return (
    <div className="mt-4 flex flex-col gap-1.5">
      <label htmlFor="essay" className="text-[13px] font-semibold text-nav-muted">
        {words.answer}
      </label>
      <Textarea
        id="essay"
        rows={8}
        maxLength={question.max_length}
        value={value}
        readOnly={busy}
        placeholder={words.placeholder}
        aria-describedby="essay-hint"
        className="rounded-[10px] text-base leading-[1.8]"
        onChange={(event) => onChange(event.target.value)}
      />
      <div id="essay-hint" className="flex justify-between gap-3 text-xs text-muted-foreground">
        <span>{words.byHand}</span>
        <bdi dir="ltr">{words.count(value.length, question.max_length)}</bdi>
      </div>
    </div>
  );
}
