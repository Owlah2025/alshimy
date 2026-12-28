"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Textarea } from "@/components/ui/textarea";
import { fieldCode } from "@/lib/admin/messages";
import { questionsApi, type IntakeSwitch as Intake } from "@/lib/api/admin-questions";
import { strings } from "@/lib/strings";
import { Notice, type NoticeValue } from "../notice";
import { describe } from "../panel";
import { SwitchLine } from "../switch-line";
import { useAction } from "../use-action";

const words = strings.inbox.intake;

/** «استقبال الأسئلة» (Admin artboard): the switch acts at once, because closing is for when too many arrive (FR-006). */
export function IntakeSwitch({ initial }: { initial: Intake }) {
  const id = `${React.useId()}-message`;
  const [stored, setStored] = React.useState(initial);
  const [message, setMessage] = React.useState(initial.message);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const { busy, run } = useAction();

  const save = (open: boolean) =>
    void run(async () => {
      setNotice(null);
      try {
        const next = await questionsApi.setIntake({ open, message });
        setNotice({ ok: next.open === stored.open ? words.messageSaved : next.open ? words.opened : words.closed });
        setStored(next);
        setMessage(next.message);
      } catch (error) {
        setNotice({ error });
      }
    });
  const tooLong = notice && "error" in notice && fieldCode(notice.error, "message") === "TOO_LONG" ? words.tooLong : undefined;

  return (
    <section aria-label={words.label} data-testid="question-intake" className="mt-5 flex flex-col gap-3 rounded-lg border border-border bg-card p-3.5">
      <SwitchLine label={words.label} hint={words.hint} checked={stored.open} disabled={busy} onChange={save} />
      <Field compact label={words.message} htmlFor={id} hint={words.messageHint} error={tooLong}>
        <Textarea
          rows={2}
          value={message}
          placeholder={strings.public.ask.closed}
          onChange={(event) => setMessage(event.target.value)}
          className="resize-y text-small"
          {...describe(id, tooLong, words.messageHint)}
        />
      </Field>
      {message.trim() === stored.message ? null : (
        <Button type="button" variant="secondary" size="sm" className="self-start text-small" disabled={busy} onClick={() => save(stored.open)}>
          {words.saveMessage}
        </Button>
      )}
      <Notice value={notice} />
    </section>
  );
}
