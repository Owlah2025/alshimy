"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { questionsApi, type Question, type StoredAnswer } from "@/lib/api/admin-questions";
import { fieldsOf, inputOf } from "@/lib/questions/desk";
import { isOvertaken, sameAnswer } from "@/lib/questions/draft";
import { strings } from "@/lib/strings";
import { useAction } from "../use-action";
import { AnswerEditor, type AnswerErrors } from "./answer-editor";
import { Conflict } from "./conflict";
import { answerErrors, whatIsMissing } from "./draft-form";
import type { VoicePending } from "./recorder";

const words = strings.desk.correction;
const { leave, answer: name } = strings.desk;

/**
 * «تعديل الرد»: the sent answer in the same fields. Nothing leaves the page before «عدّل», because the asker and the
 * visitors read this answer (FR-015).
 */
export function CorrectionForm({
  question,
  answer,
  change,
  onDirty,
  onBegin,
  onDone,
}: {
  question: Question;
  answer: StoredAnswer;
  change: (run: (version: number) => Promise<Question>) => Promise<Question>;
  onDirty: (dirty: boolean) => void;
  onBegin: (question: Question) => void;
  /** With what was done, or null when nothing was. */
  onDone: (said: string | null) => void;
}) {
  const id = React.useId();
  const note = React.useRef<HTMLParagraphElement>(null);
  const [fields, setFields] = React.useState(() => fieldsOf(answer));
  const [resend, setResend] = React.useState(false);
  const [asking, setAsking] = React.useState<"leave" | "published" | null>(null);
  const [missing, setMissing] = React.useState<AnswerErrors>({});
  /** The version that this correction may take the place of, when it is not the page's. */
  const [instead, setInstead] = React.useState<number | null>(null);
  const [voice, setVoice] = React.useState<VoicePending>(null);
  const { busy, error, setError, run } = useAction();
  const errors: AnswerErrors = { ...answerErrors(error), ...missing };

  const dirty = resend || voice !== null || !sameAnswer(inputOf(fields), inputOf(fieldsOf(answer)));
  React.useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);
  React.useEffect(() => note.current?.focus(), []);

  const save = () =>
    void run(async () => {
      setAsking(null);
      await change((version) => questionsApi.correct(question.id, instead ?? version, inputOf(fields), resend));
      onDone(resend ? words.doneAndSent : words.done);
    });
  const submit = () => {
    const problems = whatIsMissing(fields);
    setMissing(problems);
    setError(null);
    if (Object.keys(problems).length > 0) document.getElementById(problems.text ? `${id}-text` : `${id}-minute`)?.focus();
    else if (!dirty) onDone(null);
    else if (question.published) setAsking("published");
    else save();
  };

  return (
    <form
      noValidate
      aria-label={name}
      data-testid="correction"
      className="flex flex-col gap-3 border-t border-table-line pt-3.5"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      <p ref={note} tabIndex={-1} className="rounded-md bg-sh-navy-50 px-3 py-2 text-small leading-[1.7] text-sh-navy-700 focus:outline-none dark:bg-secondary dark:text-primary">
        {words.note}
      </p>
      {isOvertaken(error) ? (
        <Conflict
          id={question.id}
          onTake={onBegin}
          mayKeep={(theirs) => theirs.status === "answered"}
          onKeep={(theirs) => {
            setInstead(theirs.version);
            setError(null);
          }}
        />
      ) : null}
      <AnswerEditor
        id={id}
        questionID={question.id}
        recorded={answer.voice?.id ?? null}
        fields={fields}
        onPending={setVoice}
        errors={errors}
        staysPrivate={answer.visibility === "private"}
        onChange={(next) => {
          setMissing({});
          if (!isOvertaken(error)) setError(null);
          setFields(next);
        }}
      />
      {question.personal_deleted ? null : (
        <label className="flex min-h-11 cursor-pointer items-center gap-2.5 text-small">
          <input type="checkbox" checked={resend} onChange={(event) => setResend(event.target.checked)} className="size-[18px] shrink-0 accent-primary" />
          {words.resend}
        </label>
      )}
      {error && !isOvertaken(error) && Object.keys(errors).length === 0 ? (
        <p role="alert" className="text-small font-medium text-destructive">
          {adminMessage(error)}
        </p>
      ) : null}
      {voice ? (
        <p id={`${id}-voice`} className="text-[13px] text-muted-foreground">
          {strings.desk.recorder[voice]}
        </p>
      ) : null}
      <div className="flex gap-2">
        <Button type="submit" className="flex-1" disabled={busy || isOvertaken(error) || voice !== null} aria-describedby={voice ? `${id}-voice` : undefined}>
          {busy ? words.saving : words.submit}
        </Button>
        <Button type="button" variant="secondary" disabled={busy} onClick={() => (dirty ? setAsking("leave") : onDone(null))}>
          {strings.content.cancel}
        </Button>
      </div>
      <ConfirmDialog
        open={asking === "published"}
        onOpenChange={(next) => setAsking(next ? "published" : null)}
        title={words.published.title}
        body={words.published.body}
        confirmLabel={words.submit}
        cancelLabel={strings.content.cancel}
        tone="default"
        onConfirm={save}
        testID="correct-published"
      />
      <ConfirmDialog
        open={asking === "leave"}
        onOpenChange={(next) => setAsking(next ? "leave" : null)}
        title={leave.title}
        body={leave.body}
        confirmLabel={leave.confirm}
        cancelLabel={leave.cancel}
        onConfirm={() => onDone(null)}
        testID="leave-correction"
      />
    </form>
  );
}
