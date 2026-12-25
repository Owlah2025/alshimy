"use client";

import * as React from "react";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { closeReasons, questionsApi, type CloseReason, type QuestionRow } from "@/lib/api/admin-questions";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";
import { useAction } from "../use-action";

const words = strings.inbox.closing;

/** «قفل من غير رد», for one question or for many: the reason is what the asker reads. */
export function CloseDialog({
  questions,
  open,
  onOpenChange,
  onClosed,
  close = (reason) => questionsApi.close(questions, reason),
}: {
  questions: Pick<QuestionRow, "id" | "version">[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** With what happened, in words. */
  onClosed: (said: string) => void;
  /** Another way to close, for a page that has more to wait for. */
  close?: (reason: CloseReason) => Promise<void>;
}) {
  const id = React.useId();
  const [reason, setReason] = React.useState<CloseReason | null>(null);
  const { busy, error, setError, run } = useAction();
  const many = questions.length > 1;
  const counted = countOf(questions.length, "question");

  const change = (next: boolean) => {
    if (busy) return;
    if (next) {
      setReason(null);
      setError(null);
    }
    onOpenChange(next);
  };
  const confirm = () =>
    void run(async () => {
      if (reason === null) return;
      await close(reason);
      onOpenChange(false);
      onClosed(many ? words.doneMany(counted) : words.done);
      setReason(null);
    });

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={change}
      title={many ? words.titleMany(counted) : words.title}
      body={many ? words.bodyMany : words.body}
      confirmLabel={words.confirm}
      cancelLabel={strings.content.cancel}
      busy={busy}
      confirmDisabled={reason === null}
      onConfirm={confirm}
      error={error ? adminMessage(error) : undefined}
      testID="close-questions"
    >
      <fieldset className="flex flex-col">
        <legend className="mb-1 text-[13px] font-semibold text-nav-muted">{words.reason}</legend>
        {closeReasons.map((name) => (
          <label key={name} className="flex min-h-11 cursor-pointer items-center gap-2.5 text-small">
            <input
              type="radio"
              name={`${id}-reason`}
              value={name}
              checked={reason === name}
              onChange={() => setReason(name)}
              className="size-[18px] shrink-0 accent-primary"
            />
            {words.reasons[name]}
          </label>
        ))}
      </fieldset>
    </ConfirmDialog>
  );
}
