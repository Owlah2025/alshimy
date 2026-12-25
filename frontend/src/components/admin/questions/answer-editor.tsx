"use client";

import * as React from "react";
import { Link2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { secondOf, type AnswerFields } from "@/lib/questions/desk";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { describe, textButtonClass } from "../panel";
import { RadioSegmented } from "../radio-segmented";
import { LessonPicker } from "./lesson-picker";
import { AnswerRecorder, type VoicePending } from "./recorder";

const words = strings.desk;

export type AnswerErrors = Partial<Record<"text" | "voice_id" | "item_id" | "item_at_sec" | "visibility", string>>;

/** The fields of an answer (Admin artboard): its text, its recording, the lesson it points to, and who can read it. */
export function AnswerEditor({
  id,
  questionID,
  recorded,
  fields,
  onChange,
  onPending,
  errors,
  staysPrivate = false,
  saved,
}: {
  id: string;
  questionID: string;
  /** The recording that the server has for this question. */
  recorded: string | null;
  fields: AnswerFields;
  onChange: (fields: AnswerFields) => void;
  onPending: (pending: VoicePending) => void;
  errors: AnswerErrors;
  /** The answer was sent to the asker alone, and that does not change any more (BR-N4). */
  staysPrivate?: boolean;
  /** Under the text: whether it is kept. */
  saved?: React.ReactNode;
}) {
  const [picking, setPicking] = React.useState(false);
  const text = React.useRef<HTMLTextAreaElement>(null);
  const { lesson, voice, minute } = fields;
  const edit = (change: Partial<AnswerFields>) => onChange({ ...fields, ...change });

  // As high as what is written in it.
  React.useLayoutEffect(() => {
    const field = text.current;
    if (!field) return;
    field.style.height = "auto";
    field.style.height = `${field.scrollHeight + 2}px`;
  }, [fields.text]);

  // Only what was written to its end is wrong: «12:» is on its way.
  const [left, setLeft] = React.useState(false);
  const minuteError = errors.item_at_sec ?? (left && secondOf(fields) === undefined ? words.minuteWrong : undefined);

  return (
    <>
      <Field compact optional label={words.text} htmlFor={`${id}-text`} error={errors.text}>
        <Textarea
          {...describe(`${id}-text`, errors.text)}
          ref={text}
          rows={3}
          // An empty field would turn to the left.
          dir={fields.text === "" ? undefined : "auto"}
          value={fields.text}
          placeholder={words.textPlaceholder}
          onChange={(event) => edit({ text: event.target.value })}
          className="overflow-hidden text-[15px]"
        />
      </Field>
      {saved}
      <AnswerRecorder
        questionID={questionID}
        voice={voice}
        stored={recorded}
        error={errors.voice_id}
        onChange={(next) => edit({ voice: next })}
        onPending={onPending}
      >
        {lesson ? null : (
          <Button type="button" variant="secondary" className="h-[52px] rounded-[10px] border-input bg-card text-small" onClick={() => setPicking(true)}>
            <Link2 aria-hidden />
            {words.link}
          </Button>
        )}
      </AnswerRecorder>
      {lesson ? (
        <div role="group" aria-label={words.linkedAria} data-testid="linked-lesson" className="flex flex-col gap-2 rounded-md bg-sh-navy-50 px-3 py-2.5 dark:bg-secondary">
          <div className="flex flex-wrap items-center justify-between gap-x-3">
            <span className="flex min-w-0 flex-col text-[13px] text-sh-navy-700 dark:text-primary">
              <span className="font-semibold">{lesson.title}</span>
              {lesson.series ? <span>{lesson.series}</span> : null}
            </span>
            <span className="flex">
              <button type="button" className={textButtonClass} onClick={() => setPicking(true)}>
                {words.otherLesson}
              </button>
              <button type="button" className={cn(textButtonClass, "text-destructive")} onClick={() => edit({ lesson: null, minute: "" })}>
                {words.unlink}
              </button>
            </span>
          </div>
          <Field compact optional label={words.minute} htmlFor={`${id}-minute`} error={minuteError} className="max-w-[180px]">
            <Input
              {...describe(`${id}-minute`, minuteError)}
              controlSize="sm"
              dir="ltr"
              autoComplete="off"
              placeholder="12:40"
              maxLength={8}
              value={minute}
              onChange={(event) => {
                setLeft(false);
                edit({ minute: event.target.value });
              }}
              onBlur={() => setLeft(true)}
              className="text-end"
            />
          </Field>
          {errors.item_id ? (
            <p role="alert" className="text-sm font-medium text-destructive">
              {errors.item_id}
            </p>
          ) : lesson.public ? null : (
            <p className="text-[13px] text-muted-foreground">{words.lessonHidden}</p>
          )}
        </div>
      ) : null}
      <RadioSegmented
        id={`${id}-visibility`}
        label={words.visibility}
        value={fields.visibility}
        onChange={(visibility) => edit({ visibility })}
        describedBy={staysPrivate ? `${id}-private` : undefined}
        options={[
          { value: "private", label: words.visibilities.private },
          { value: "publishable", label: words.visibilities.publishable, disabled: staysPrivate },
        ]}
      >
        {staysPrivate ? (
          <p id={`${id}-private`} className="text-[13px] text-muted-foreground">
            {words.staysPrivate}
          </p>
        ) : null}
      </RadioSegmented>
      <LessonPicker open={picking} onOpenChange={setPicking} onChoose={(chosen) => edit({ lesson: chosen, minute: "" })} />
    </>
  );
}
