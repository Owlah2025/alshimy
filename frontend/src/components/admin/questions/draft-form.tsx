"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { adminMessage, fieldMessages } from "@/lib/admin/messages";
import { questionsApi, type Question } from "@/lib/api/admin-questions";
import { inputOf, nextWay, secondOf, sendOnce, storedOf, theirsIsOver, type AnswerFields } from "@/lib/questions/desk";
import { isEmpty, isOvertaken, type DraftSaver, type DraftState } from "@/lib/questions/draft";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { useAction } from "../use-action";
import { AnswerEditor, type AnswerErrors } from "./answer-editor";
import { Conflict } from "./conflict";
import type { VoicePending } from "./recorder";

const words = strings.desk;

/** An answer that is not sent yet. It is kept on the server while it is written (FR-013). */
export function DraftForm({
  question,
  telegram,
  fields,
  saving,
  saver,
  onFields,
  onPending,
  onSent,
  onTake,
  onKeep,
}: {
  question: Question;
  telegram: boolean;
  fields: AnswerFields;
  saving: { state: DraftState; error?: unknown };
  saver: DraftSaver;
  onFields: (fields: AnswerFields) => void;
  /** Whether there is a recording that the answer does not have yet. */
  onPending: (pending: boolean) => void;
  onSent: (question: Question) => void;
  onTake: (theirs: Question) => void;
  onKeep: (theirs: Question) => void;
}) {
  const id = React.useId();
  const { busy, error, setError, run } = useAction();
  const [missing, setMissing] = React.useState<AnswerErrors>({});
  const [voice, setVoice] = React.useState<VoicePending>(null);
  React.useEffect(() => {
    onPending(voice !== null);
    return () => onPending(false);
  }, [voice, onPending]);
  const { state } = saving;
  const refused = error ?? (state === "refused" ? saving.error : null);
  const errors: AnswerErrors = { ...answerErrors(refused), ...missing };
  const overtaken = state === "conflict";

  const send = () => {
    const answer = inputOf(fields);
    const problems = whatIsMissing(fields);
    setMissing(problems);
    setError(null);
    if (Object.keys(problems).length > 0) {
      document.getElementById(problems.text ? `${id}-text` : `${id}-minute`)?.focus();
      return;
    }
    void run(async () => {
      let after = question;
      await saver.finish(async (version) => {
        after = await sendOnce(
          answer,
          () => questionsApi.send(question.id, version, answer),
          () => questionsApi.read(question.id),
        );
        return storedOf(after);
      });
      onSent(after);
    });
  };

  return (
    <form
      noValidate
      aria-label={words.answer}
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        send();
      }}
    >
      {overtaken ? <Conflict id={question.id} onTake={onTake} mayKeep={(theirs) => !theirsIsOver(theirs)} onKeep={onKeep} /> : null}
      <AnswerEditor
        id={id}
        questionID={question.id}
        recorded={question.answer?.voice?.id ?? null}
        fields={fields}
        onPending={setVoice}
        errors={errors}
        onChange={(next) => {
          setMissing({});
          setError(null);
          onFields(next);
        }}
        saved={
          <p role="status" data-testid="draft-state" className={cn("-mt-1.5 min-h-5 text-xs", state === "failed" || state === "refused" ? "text-destructive" : "text-muted-foreground")}>
            {state === "saving" || state === "saved" || state === "failed" || state === "refused" ? words.states[state] : null}
          </p>
        }
      />
      {error && !isOvertaken(error) && Object.keys(errors).length === 0 ? (
        <p role="alert" className="text-small font-medium text-destructive">
          {adminMessage(error)}
        </p>
      ) : null}
      <div className="flex flex-col gap-1.5">
        <p id={`${id}-way`} className="text-[13px] text-muted-foreground">
          {voice ? words.recorder[voice] : words.way[nextWay(question, telegram)]}
        </p>
        <Button type="submit" className="w-full" disabled={busy || overtaken || voice !== null} aria-describedby={`${id}-way`}>
          {busy ? words.sending : words.send}
        </Button>
      </div>
    </form>
  );
}

/** What the server did not take, under the field it is about. */
export function answerErrors(error: unknown): AnswerErrors {
  const said = fieldMessages(error);
  return {
    ...said,
    ...(said.item_id ? { item_id: words.lessonGone } : {}),
    ...(said.item_at_sec ? { item_at_sec: words.minuteWrong } : {}),
  };
}

export function whatIsMissing(fields: AnswerFields): AnswerErrors {
  return {
    ...(isEmpty(inputOf(fields)) ? { text: words.empty } : {}),
    ...(secondOf(fields) === undefined ? { item_at_sec: words.minuteWrong } : {}),
  };
}
