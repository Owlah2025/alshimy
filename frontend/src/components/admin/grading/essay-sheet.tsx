"use client";

import * as React from "react";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import type { MarkedQuestion } from "@/lib/api/admin-attempts";
import type { ExamQuestion } from "@/lib/api/admin-exams";
import { PRESSED_MS, TYPED_MS, type Mark, type MarkState } from "@/lib/exams/marks";
import { strings } from "@/lib/strings";
import { westernDigits } from "@/lib/upload/match";
import { cn } from "@/lib/utils";
import { describe } from "../panel";

const words = strings.grading;
/** Up to here the points are buttons, above it a field. */
const MOST_BUTTONS = 10;
const LONGEST_COMMENT = 1000;

/** One essay with its answer, the notes and what the admin gives for it (AdminGrading artboard). */
export function EssaySheet({
  question,
  mine,
  mark,
  state,
  refusal,
  onChange,
}: {
  question: Extract<ExamQuestion, { kind: "essay" }>;
  mine: MarkedQuestion["mine"];
  mark: Mark;
  state?: MarkState;
  /** Why the server does not take the mark as it is. */
  refusal: string | null;
  /** Null when the points stand and are only read. */
  onChange: ((change: Partial<Mark>, ms: number) => void) | null;
}) {
  const id = `essay-${question.id}`;
  const empty = (mine ?? "").trim() === "";
  return (
    <article aria-labelledby={id} data-testid="essay" className="flex flex-col gap-3 rounded-lg border border-border bg-card p-[18px]">
      <header className="flex items-start justify-between gap-2.5">
        <h3 id={id} className="min-w-0 whitespace-pre-line break-words font-display text-[21px] font-bold leading-[1.5] text-heading">
          {question.text}
        </h3>
        <span className="shrink-0 text-xs font-semibold text-badge-ongoing-foreground">{words.worth(question.points)}</span>
      </header>
      <div>
        <p className="mb-1 text-xs font-semibold text-muted-foreground">{words.answer}</p>
        <p
          dir={empty ? undefined : "auto"}
          data-testid="essay-answer"
          className={cn("whitespace-pre-line break-words rounded-md bg-background px-3.5 py-3 text-base leading-[1.9]", empty && "text-muted-foreground")}
        >
          {empty ? words.noAnswer : mine}
        </p>
      </div>
      {question.notes ? (
        <div className="border-s-[3px] border-sh-gold-500 px-3 py-2 text-[13px] leading-[1.7] text-nav-muted">
          <p className="whitespace-pre-line break-words">
            <b className="font-bold text-badge-ongoing-foreground">{words.notes}</b> {question.notes}
          </p>
          <p className="text-xs text-muted-foreground">{words.notesFor}</p>
        </div>
      ) : null}
      {onChange ? (
        <>
          <Points question={question} points={mark.points} onChange={(points) => onChange({ points }, PRESSED_MS)} />
          <Field compact optional label={words.comment} htmlFor={`${id}-comment`} error={refusal ?? undefined} announceError>
            <Textarea
              {...describe(`${id}-comment`, refusal ?? undefined)}
              rows={1}
              maxLength={LONGEST_COMMENT}
              placeholder={words.commentHint}
              value={mark.comment}
              onChange={(event) => onChange({ comment: event.target.value }, TYPED_MS)}
              className="min-h-11 px-3 py-2 text-small [field-sizing:content]"
            />
          </Field>
          <p role="status" className={cn("-mt-1.5 min-h-5 text-xs", state === "failed" ? "font-semibold text-destructive" : "text-muted-foreground")}>
            {state === undefined || state === "refused" ? "" : words.states[state]}
          </p>
        </>
      ) : (
        <Given mark={mark} most={question.points} />
      )}
    </article>
  );
}

/** What stands for an essay when nothing can be given any more. */
function Given({ mark, most }: { mark: Mark; most: number }) {
  return (
    <div className="flex flex-col gap-1 text-small">
      <p>
        <span className="text-[13px] font-semibold text-nav-muted">{words.points}</span>{" "}
        <b className="font-bold text-badge-ongoing-foreground">{mark.points === null ? "–" : words.of(mark.points, most)}</b>
      </p>
      {mark.comment ? (
        <p className="whitespace-pre-line break-words">
          <span className="text-[13px] font-semibold text-nav-muted">{words.comment}:</span> {mark.comment}
        </p>
      ) : null}
    </div>
  );
}

function Points({ question, points, onChange }: { question: { id: string; points: number }; points: number | null; onChange: (points: number | null) => void }) {
  const id = `points-${question.id}`;
  if (question.points > MOST_BUTTONS) return <PointsField id={id} most={question.points} points={points} onChange={onChange} />;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
      <span id={id} className="text-[13px] font-semibold text-nav-muted">
        {words.points}
      </span>
      <div role="radiogroup" aria-labelledby={id} className="flex flex-wrap gap-1.5">
        {Array.from({ length: question.points + 1 }, (_, value) => (
          <label
            key={value}
            className={cn(
              "relative flex size-10 cursor-pointer items-center justify-center rounded-md border text-[15px] font-semibold",
              "has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring has-[:focus-visible]:ring-offset-1 has-[:focus-visible]:ring-offset-card",
              points === value ? "border-primary bg-primary text-primary-foreground" : "border-input bg-card text-foreground hover:bg-accent",
            )}
          >
            {/* 40px as drawn: the clear radio over it is 44px high. */}
            <input
              type="radio"
              name={id}
              value={value}
              checked={points === value}
              onChange={() => onChange(value)}
              className="absolute -inset-x-[3px] -inset-y-0.5 h-11 w-[46px] cursor-pointer opacity-0"
            />
            {value}
          </label>
        ))}
      </div>
    </div>
  );
}

/** A field for an essay of more than ten points. What is no whole number within its points is said and not sent. */
function PointsField({ id, most, points, onChange }: { id: string; most: number; points: number | null; onChange: (points: number | null) => void }) {
  const [text, setText] = React.useState(points === null ? "" : String(points));
  const read = (value: string): number | null | undefined => {
    const digits = westernDigits(value.trim());
    if (digits === "") return null;
    return /^\d{1,3}$/.test(digits) && Number(digits) <= most ? Number(digits) : undefined;
  };
  // Another admin gave other points meanwhile.
  const [known, setKnown] = React.useState(points);
  if (points !== known) {
    setKnown(points);
    if (read(text) !== points) setText(points === null ? "" : String(points));
  }
  const error = read(text) === undefined ? words.pointsRange(most) : undefined;
  return (
    <Field compact label={words.points} htmlFor={id} hint={words.pointsRange(most)} error={error} className="max-w-[160px]">
      <Input
        {...describe(id, error, words.pointsRange(most))}
        controlSize="sm"
        inputMode="numeric"
        className="text-center font-semibold"
        value={text}
        onChange={(event) => {
          setText(event.target.value);
          const value = read(event.target.value);
          // A half-typed number is not given: the essay is open again until it is right.
          setKnown(value ?? null);
          onChange(value ?? null);
        }}
      />
    </Field>
  );
}
