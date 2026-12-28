"use client";

import * as React from "react";
import { flushSync } from "react-dom";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { adminMessage, fieldMessages } from "@/lib/admin/messages";
import { questionsApi, type Finding, type Question } from "@/lib/api/admin-questions";
import { isOvertaken } from "@/lib/questions/draft";
import {
  allFindings,
  findingsOf,
  isPublishedAs,
  standing,
  withoutFinding,
  wordingErrors,
  wordingOf,
  wordingToSend,
  type WordingErrors,
  type WordingFields,
} from "@/lib/questions/publish";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { describe, textButtonClass } from "../panel";
import { useAction } from "../use-action";
import type { Change, Unpublished } from "./publishing";

const words = strings.desk.publish;

/**
 * The words of a question for everybody. They are written by an admin and begin empty: the asker's own text is never
 * published by itself. What may say who asked is shown with its place before «انشر برضه» can be pressed (FR-032).
 */
export function PublishForm({
  question,
  categories,
  written,
  onWrite,
  change,
  onCorrect,
  onDirty,
  onDone,
  onCancel,
}: {
  question: Question;
  categories: { id: string; name: string }[];
  written: Unpublished;
  onWrite: (written: Unpublished) => void;
  change: Change;
  /** Opens the answer to change it. */
  onCorrect: () => void;
  onDirty: (dirty: boolean) => void;
  onDone: (question: Question) => void;
  /** Leaves the words of a published question as they are. Null when it is not published. */
  onCancel: (() => void) | null;
}) {
  const id = React.useId();
  const { fields, reviewed, found } = written;
  const [missing, setMissing] = React.useState<WordingErrors>({});
  const [changed, setChanged] = React.useState(false);
  const places = React.useRef<HTMLDivElement>(null);
  const { busy, error, setError, run } = useAction();
  const refused = fieldMessages(error);
  const errors: WordingErrors & { category?: string } = { title: refused.title, body: refused.body, category: refused.category_id, ...missing };
  const shown = standing(found, fields);

  const before = wordingOf(question);
  const dirty = fields.title !== before.title || fields.body !== before.body || fields.category !== undefined;
  React.useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);

  const write = (next: Partial<WordingFields>) => {
    setMissing({});
    setError(null);
    onWrite({ ...written, fields: { ...fields, ...next } });
  };

  const publish = () =>
    void run(async () => {
      setChanged(false);
      const wording = wordingToSend(fields, question);
      try {
        onDone(await change((version) => questionsApi.publish(question.id, version, wording, shown)));
      } catch (failure) {
        const refusedFor = findingsOf(failure);
        if (refusedFor) {
          // The box has to be there before it can have the focus.
          flushSync(() => onWrite({ ...written, found: allFindings(shown, refusedFor) }));
          places.current?.focus();
          return;
        }
        if (!isOvertaken(failure)) throw failure;
        // Whoever publishes says that they read the answer, so it is read again when it is another one.
        const now = await change(() => questionsApi.read(question.id));
        if (isPublishedAs(now, wording)) return onDone(now);
        onWrite({ fields, reviewed: false, found: [] });
        setChanged(true);
      }
    });

  const submit = () => {
    const problems = wordingErrors(fields, reviewed);
    setMissing(problems);
    setError(null);
    const first = (["title", "body", "reviewed"] as const).find((name) => problems[name]);
    if (first) document.getElementById(`${id}-${first}`)?.focus();
    else publish();
  };

  const takeOut = ({ where, text }: Finding) => {
    if (where === "answer") return onCorrect();
    write({ [where]: withoutFinding(fields[where], text) });
    document.getElementById(`${id}-${where}`)?.focus();
  };

  const hasFieldError = Object.values(errors).some(Boolean);
  return (
    <form
      noValidate
      aria-label={words.heading}
      data-testid="publish-form"
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      {changed ? (
        <p role="alert" className="rounded-[10px] border border-destructive/30 bg-destructive/10 p-3 text-small font-semibold text-destructive">
          {words.changed}
        </p>
      ) : null}
      <Field compact required label={words.title} htmlFor={`${id}-title`} hint={words.titleHint} error={errors.title}>
        <Input
          {...describe(`${id}-title`, errors.title, words.titleHint)}
          aria-required
          dir={fields.title === "" ? undefined : "auto"}
          autoComplete="off"
          value={fields.title}
          onChange={(event) => write({ title: event.target.value })}
          className="text-[15px]"
        />
      </Field>
      <Field compact optional label={words.body} htmlFor={`${id}-body`} error={errors.body}>
        <Textarea
          {...describe(`${id}-body`, errors.body)}
          rows={4}
          dir={fields.body === "" ? undefined : "auto"}
          value={fields.body}
          onChange={(event) => write({ body: event.target.value })}
          className="text-[15px]"
        />
        {fields.body === "" ? (
          <button
            type="button"
            className={`${textButtonClass} self-start px-0`}
            onClick={() => {
              write({ body: question.question });
              document.getElementById(`${id}-body`)?.focus();
            }}
          >
            {words.copyBody}
          </button>
        ) : null}
      </Field>
      <Field compact label={words.category} htmlFor={`${id}-category`} error={errors.category}>
        <Select
          {...describe(`${id}-category`, errors.category)}
          controlSize="sm"
          value={wordingToSend(fields, question).category_id ?? ""}
          onChange={(event) => write({ category: event.target.value || null })}
        >
          <option value="">{strings.desk.noCategory}</option>
          {categories.map((category) => (
            <option key={category.id} value={category.id}>
              {category.name}
            </option>
          ))}
        </Select>
      </Field>
      <div className="flex flex-col">
        {question.personal_deleted ? (
          <p id={`${id}-name-gone`} data-testid="name-gone" className="text-small text-muted-foreground">
            {words.nameGone}
          </p>
        ) : null}
        <label className="flex min-h-11 cursor-pointer items-center gap-2.5 text-small leading-[1.7]">
          <input
            id={`${id}-reviewed`}
            type="checkbox"
            checked={reviewed}
            aria-required
            aria-invalid={errors.reviewed ? true : undefined}
            aria-describedby={
              [question.personal_deleted && `${id}-name-gone`, errors.reviewed && `${id}-reviewed-error`].filter(Boolean).join(" ") || undefined
            }
            onChange={(event) => {
              setMissing({});
              onWrite({ ...written, reviewed: event.target.checked });
            }}
            className="size-[18px] shrink-0 accent-primary"
          />
          {words.reviewed}
        </label>
        {errors.reviewed ? (
          <p id={`${id}-reviewed-error`} className="text-sm font-medium text-destructive">
            {errors.reviewed}
          </p>
        ) : null}
      </div>
      {shown.length > 0 ? (
        <div ref={places} tabIndex={-1} role="alert" data-testid="findings" className="flex flex-col gap-1 rounded-[10px] border border-destructive/30 bg-destructive/10 p-3.5 focus:outline-none">
          <p className="text-small font-semibold text-destructive">{words.found}</p>
          <ul className="flex flex-col">
            {shown.map((one) => (
              <li key={`${one.where} ${one.kind} ${one.text}`} className="flex flex-wrap items-center justify-between gap-x-3">
                <span className="min-w-0 text-small">
                  <bdi className="break-words font-semibold">{one.text}</bdi>
                  <span className="text-muted-foreground">
                    {" · "}
                    {words.kinds[one.kind]} {words.places[one.where]}
                  </span>
                </span>
                <button
                  type="button"
                  className={cn(textButtonClass, "px-0")}
                  aria-label={one.where === "answer" ? undefined : words.takeOutAria(one.text)}
                  onClick={() => takeOut(one)}
                >
                  {one.where === "answer" ? words.correctAnswer : words.takeOut}
                </button>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {error && !hasFieldError ? (
        <p role="alert" className="text-small font-medium text-destructive">
          {adminMessage(error)}
        </p>
      ) : null}
      <div className="flex gap-2">
        <Button type="submit" className="flex-1" disabled={busy}>
          {busy ? (onCancel ? words.savingWords : words.publishing) : shown.length > 0 ? words.anyway : onCancel ? words.saveWords : words.submit}
        </Button>
        {onCancel ? (
          <Button type="button" variant="secondary" disabled={busy} onClick={onCancel}>
            {strings.content.cancel}
          </Button>
        ) : null}
      </div>
    </form>
  );
}
