"use client";

import { X } from "lucide-react";
import * as React from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { fieldMessages } from "@/lib/admin/messages";
import type { ExamQuestion, QuestionKind } from "@/lib/api/admin-exams";
import { formOf, isChanged, LEAST_OPTIONS, MOST_OPTIONS, questionOf, type QuestionForm as Form } from "@/lib/exams/question-form";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { Notice, type NoticeValue } from "../notice";
import { describe, iconButtonClass, textButtonClass } from "../panel";
import { RadioSegmented } from "../radio-segmented";
import { useAction } from "../use-action";

const words = strings.examBuilder.question;
const windows = strings.examBuilder.windows;
const kinds = (Object.entries(strings.examBuilder.kinds) as [QuestionKind, string][]).map(([value, label]) => ({ value, label }));
const newID = () => crypto.randomUUID();

/** The numbers that the artboard offers (D21). */
const POINTS = [3, 5, 10];
const LENGTHS = [800, 1500, 3000];

/** One question (AdminExam artboard), saved by its own button. It may have gaps: publishing names them. */
export function QuestionForm({
  question,
  number,
  fresh,
  canUp,
  canDown,
  onSave,
  onRemove,
  onMove,
  onDirty,
  headingRef,
}: {
  question: ExamQuestion;
  number: number;
  /** Not on the server yet: it cannot move, and to delete it is to let go of it. */
  fresh: boolean;
  canUp: boolean;
  canDown: boolean;
  onSave: (question: ExamQuestion) => Promise<ExamQuestion>;
  onRemove: () => Promise<void>;
  onMove: (by: -1 | 1) => Promise<void>;
  onDirty: (dirty: boolean) => void;
  headingRef: React.Ref<HTMLHeadingElement>;
}) {
  const id = React.useId();
  const [form, setForm] = React.useState(() => formOf(question, newID));
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const [removing, setRemoving] = React.useState(false);
  const action = useAction();
  const dirty = isChanged(form, question, newID);
  React.useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);

  const edit = (change: Partial<Form>) => {
    setForm((current) => ({ ...current, ...change }));
    setNotice(null);
  };
  const run = (work: () => Promise<string | void>) =>
    void action.run(async () => {
      setNotice(null);
      setFields({});
      try {
        const done = await work();
        if (done) setNotice({ ok: done });
      } catch (error) {
        setFields(fieldMessages(error));
        setNotice({ error });
      }
    });
  const save = () =>
    run(async () => {
      const sent = form;
      const saved = await onSave(questionOf(sent));
      // What was written while it was on its way stays.
      setForm((current) => (current === sent ? formOf(saved, newID) : current));
      return words.saved;
    });
  const move = (by: -1 | 1) =>
    run(async () => {
      await onMove(by);
      return words.moved(number + by);
    });

  return (
    <section aria-label={words.number(number)} data-testid="exam-question" className="rounded-lg border border-border bg-card p-[18px]">
      <form
        noValidate
        className="flex flex-col gap-3.5"
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <h2 ref={headingRef} tabIndex={-1} className="font-body text-lg font-semibold text-heading focus:outline-none">
            {words.number(number)}
          </h2>
          <div className="w-full min-w-0 sm:w-[340px]">
            <RadioSegmented id={`${id}-kind`} label={words.kind} hideLabel options={kinds} value={form.kind} onChange={(kind) => edit({ kind })} />
          </div>
        </div>
        <Field compact label={words.text} htmlFor={`${id}-text`} error={fields.text}>
          <Textarea
            {...describe(`${id}-text`, fields.text)}
            rows={3}
            className="resize-y px-3 py-2.5 text-[15px]"
            value={form.text}
            onChange={(event) => edit({ text: event.target.value })}
          />
        </Field>

        {form.kind === "choice" ? <Options id={id} form={form} error={fields.options ?? fields.right} edit={edit} /> : null}
        {form.kind === "true_false" ? (
          <fieldset className="flex min-w-0 flex-col gap-2">
            <legend className="mb-1.5 text-[13px] font-semibold text-nav-muted">{words.words}</legend>
            {(["true", "false"] as const).map((word) => (
              <label key={word} className={cn(optionClass(form.rightWord === word), "min-h-11 cursor-pointer px-2.5")}>
                <RightMark name={`${id}-right`} label={words.rightAria(words[word])} checked={form.rightWord === word} onChoose={() => edit({ rightWord: word })} />
                <span className="flex-1 text-[15px]">{words[word]}</span>
                {form.rightWord === word ? <RightTag /> : null}
              </label>
            ))}
          </fieldset>
        ) : null}
        {form.kind !== "essay" ? (
          <Field compact optional label={words.explanation} htmlFor={`${id}-explanation`} error={fields.explanation}>
            <Input
              {...describe(`${id}-explanation`, fields.explanation)}
              controlSize="sm"
              placeholder={words.explanationExample}
              value={form.explanation}
              onChange={(event) => edit({ explanation: event.target.value })}
            />
          </Field>
        ) : (
          <>
            <div className="grid gap-3 sm:grid-cols-2">
              <NumberField
                id={`${id}-points`}
                label={words.points}
                hint={words.pointsHint}
                error={fields.points}
                quick={POINTS}
                value={form.points}
                onChange={(points) => edit({ points })}
              />
              <NumberField
                id={`${id}-length`}
                label={words.maxLength}
                hint={words.maxLengthHint}
                error={fields.max_length}
                quick={LENGTHS}
                value={form.maxLength}
                onChange={(maxLength) => edit({ maxLength })}
              />
            </div>
            <Field compact label={words.notes} htmlFor={`${id}-notes`} error={fields.notes}>
              <Textarea
                {...describe(`${id}-notes`, fields.notes)}
                rows={3}
                className="resize-y px-3 py-2.5 text-small"
                value={form.notes}
                onChange={(event) => edit({ notes: event.target.value })}
              />
            </Field>
            <p className="rounded-md bg-badge-category px-3 py-2.5 text-[13px] leading-[1.7] text-badge-category-foreground">{words.essayNote}</p>
          </>
        )}

        <Notice value={notice} />
        <div className="flex flex-wrap items-center gap-2">
          <Button type="submit" size="sm" disabled={action.busy} className="px-4 text-small">
            {action.busy ? strings.content.saving : words.save}
          </Button>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={action.busy}
            className="border-input bg-card px-4 text-small font-medium text-destructive dark:text-destructive"
            onClick={() => (fresh ? run(onRemove) : setRemoving(true))}
          >
            {words.remove}
          </Button>
          {fresh ? null : (
            <span className="ms-auto flex gap-1">
              <button type="button" className={textButtonClass} aria-disabled={!canUp} onClick={() => (canUp ? move(-1) : undefined)}>
                {words.up}
              </button>
              <button type="button" className={textButtonClass} aria-disabled={!canDown} onClick={() => (canDown ? move(1) : undefined)}>
                {words.down}
              </button>
            </span>
          )}
        </div>
      </form>
      <ConfirmDialog
        open={removing}
        onOpenChange={setRemoving}
        title={windows.removeQuestion.title}
        body={windows.removeQuestion.body}
        confirmLabel={windows.removeQuestion.confirm}
        cancelLabel={strings.content.cancel}
        busy={action.busy}
        onConfirm={() => {
          setRemoving(false);
          run(onRemove);
        }}
      />
    </section>
  );
}

const optionClass = (right: boolean) =>
  cn(
    "flex items-center gap-1 rounded-md border has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring",
    right ? "border-badge-completed-foreground bg-badge-completed" : "border-border bg-card",
  );

/** The round mark at an option. The radio over it is the target of 44px. */
function RightMark({ name, label, checked, onChoose }: { name: string; label: string; checked: boolean; onChoose: () => void }) {
  return (
    <span className="relative flex size-11 shrink-0 items-center justify-center">
      <input
        type="radio"
        name={name}
        aria-label={label}
        checked={checked}
        onChange={onChoose}
        className="absolute inset-0 size-full cursor-pointer opacity-0"
      />
      <span
        aria-hidden
        className={cn(
          "flex size-[22px] items-center justify-center rounded-full border-2 bg-card",
          checked ? "border-badge-completed-foreground" : "border-input",
        )}
      >
        {checked ? <span className="size-2.5 rounded-full bg-badge-completed-foreground" /> : null}
      </span>
    </span>
  );
}

const RightTag = () => <span className="shrink-0 px-1.5 text-xs font-semibold text-badge-completed-foreground">{words.right}</span>;

/** The options of a choice: the mark says which one is right. */
function Options({ id, form, error, edit }: { id: string; form: Form; error?: string; edit: (change: Partial<Form>) => void }) {
  const add = React.useRef<HTMLButtonElement>(null);
  const last = React.useRef<HTMLInputElement>(null);
  const added = React.useRef(false);
  React.useEffect(() => {
    if (!added.current) return;
    added.current = false;
    last.current?.focus();
  }, [form.options.length]);

  return (
    <fieldset className="flex min-w-0 flex-col gap-2" aria-describedby={error ? `${id}-options-error` : undefined}>
      <legend className="mb-1.5 text-[13px] font-semibold text-nav-muted">{words.options}</legend>
      {form.options.map((option, i) => {
        const right = form.rightOption === option.id;
        return (
          <div key={option.id} className={optionClass(right)} data-testid="exam-option">
            <RightMark name={`${id}-right`} label={words.rightAria(option.text || words.option(i + 1))} checked={right} onChoose={() => edit({ rightOption: option.id })} />
            <input
              ref={i === form.options.length - 1 ? last : undefined}
              type="text"
              aria-label={words.option(i + 1)}
              value={option.text}
              onChange={(event) =>
                edit({ options: form.options.map((other) => (other.id === option.id ? { ...other, text: event.target.value } : other)) })
              }
              className="h-11 min-w-0 flex-1 bg-transparent text-[15px] text-foreground outline-none"
            />
            {right ? <RightTag /> : null}
            {form.options.length > LEAST_OPTIONS ? (
              <button
                type="button"
                aria-label={words.removeOption(i + 1)}
                className={cn(iconButtonClass, "text-muted-foreground")}
                onClick={() => {
                  edit({ options: form.options.filter((other) => other.id !== option.id), rightOption: right ? null : form.rightOption });
                  add.current?.focus();
                }}
              >
                <X strokeWidth={1.75} aria-hidden />
              </button>
            ) : null}
          </div>
        );
      })}
      {error ? (
        <p id={`${id}-options-error`} className="text-sm font-medium text-destructive">
          {error}
        </p>
      ) : null}
      <button
        ref={add}
        type="button"
        className={cn(textButtonClass, "self-start aria-disabled:opacity-50")}
        aria-disabled={form.options.length >= MOST_OPTIONS}
        onClick={() => {
          if (form.options.length >= MOST_OPTIONS) return;
          added.current = true;
          edit({ options: [...form.options, { id: newID(), text: "" }] });
        }}
      >
        {words.addOption}
      </button>
    </fieldset>
  );
}

/** A number with the artboard's choices as shortcuts (D21). */
function NumberField({
  id,
  label,
  hint,
  error,
  quick,
  value,
  onChange,
}: {
  id: string;
  label: string;
  hint: string;
  error?: string;
  quick: number[];
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <Field compact label={label} htmlFor={id} hint={hint} error={error}>
      <div className="flex gap-1.5">
        <Input
          {...describe(id, error, hint)}
          controlSize="sm"
          inputMode="numeric"
          className="min-w-0 flex-1 text-center"
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
        {quick.map((number) => (
          <button
            key={number}
            type="button"
            aria-label={words.quick(number)}
            aria-pressed={value === String(number)}
            onClick={() => onChange(String(number))}
            className={cn(
              "h-11 min-w-11 rounded-md border px-2 text-[13px] font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              value === String(number) ? "border-primary bg-badge-category text-badge-category-foreground" : "border-input bg-card text-nav-muted hover:bg-accent",
            )}
          >
            {number}
          </button>
        ))}
      </div>
    </Field>
  );
}
