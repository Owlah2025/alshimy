"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { fieldMessages } from "@/lib/admin/messages";
import { settingsApi, type QuestionSettings, type SiteSettings } from "@/lib/api/settings";
import { strings } from "@/lib/strings";
import { Notice, type NoticeValue } from "./notice";
import { describe } from "./panel";
import { formOf } from "./settings-form";
import { SettingsCard, SettingsHeader } from "./settings-tabs";
import { SwitchLine } from "./switch-line";
import { useAction } from "./use-action";

const copy = strings.settings;
const words = copy.questions;
const intake = strings.inbox.intake;

/** The server takes no other number of questions a day. */
const LEAST = 1;
const MOST = 10;

const questionsOf = ({
  question_intake_open,
  question_closed_message,
  question_daily_limit,
  question_intro,
  answers_by_telegram,
}: SiteSettings): QuestionSettings => ({
  question_intake_open,
  question_closed_message,
  question_daily_limit,
  question_intro,
  answers_by_telegram,
});

/** الأسئلة (AdminSettings artboard; D20): saved by the button in the head, as the other tabs of the same record. */
export function QuestionSettingsForm({ initial }: { initial: SiteSettings }) {
  const router = useRouter();
  const id = React.useId();
  const [stored, setStored] = React.useState(initial);
  const [form, setForm] = React.useState(() => questionsOf(initial));
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const { busy, run } = useAction();
  const { setDirty, leave, dialog } = useLeaveGuard();

  const saved = questionsOf(stored);
  const dirty = (Object.keys(form) as (keyof QuestionSettings)[]).some((key) => form[key] !== saved[key]);
  React.useEffect(() => setDirty(dirty), [dirty, setDirty]);

  const edit = (change: Partial<QuestionSettings>) => {
    setForm((current) => ({ ...current, ...change }));
    setNotice(null);
  };
  const save = () =>
    void run(async () => {
      setNotice(null);
      setFields({});
      try {
        const next = await settingsApi.save(stored.version, { ...formOf(stored), ...form });
        setStored(next);
        setForm(questionsOf(next));
        setNotice({ ok: copy.saved });
      } catch (error) {
        setFields(fieldMessages(error));
        setNotice({ error });
      }
    });

  const limit = form.question_daily_limit;
  /** At an end the button stays where the focus is, and does nothing. */
  const step = (by: number, label: string, sign: string) => {
    const next = limit + by;
    const atEnd = next < LEAST || next > MOST;
    return (
      <Button
        type="button"
        variant="secondary"
        size="icon"
        aria-label={label}
        aria-disabled={atEnd}
        onClick={() => (atEnd ? undefined : edit({ question_daily_limit: next }))}
        className="border-input bg-card text-lg aria-disabled:opacity-50"
      >
        <span aria-hidden>{sign}</span>
      </Button>
    );
  };
  const introHint = saved.question_intro ? undefined : words.introHidden;
  const bot = stored.telegram_bot;

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
    >
      <SettingsHeader
        active="questions"
        onNavigate={(href) => leave(() => router.push(href))}
        actions={
          <Button type="submit" size="sm" disabled={busy} className="text-small">
            {busy ? strings.content.saving : copy.save}
          </Button>
        }
      />
      <Notice value={notice} className="mt-3.5" />
      <div className="mt-[18px] max-w-[760px]">
        <SettingsCard label={copy.tabs.questions}>
          <SwitchLine
            label={intake.label}
            hint={intake.hint}
            checked={form.question_intake_open}
            onChange={(question_intake_open) => edit({ question_intake_open })}
          />
          <div role="group" aria-labelledby={`${id}-limit`} aria-describedby={`${id}-limit-hint`} className="flex flex-col gap-1.5">
            <span id={`${id}-limit`} className="text-small font-medium">
              {words.limit}
            </span>
            <span className="flex items-center gap-2">
              {step(-1, words.fewer, "−")}
              <span aria-live="polite" data-testid="daily-limit" className="min-w-[60px] text-center font-semibold">
                {limit}
              </span>
              {step(1, words.more, "+")}
            </span>
            <span id={`${id}-limit-hint`} className="text-xs text-muted-foreground">
              {words.limitHint}
            </span>
            {fields.question_daily_limit ? (
              <span role="alert" className="text-sm font-medium text-destructive">
                {fields.question_daily_limit}
              </span>
            ) : null}
          </div>
          <Field compact label={intake.message} htmlFor={`${id}-message`} hint={intake.messageHint} error={fields.question_closed_message}>
            <Input
              {...describe(`${id}-message`, fields.question_closed_message, intake.messageHint)}
              controlSize="sm"
              value={form.question_closed_message}
              placeholder={strings.public.ask.closed}
              onChange={(event) => edit({ question_closed_message: event.target.value })}
            />
          </Field>
          <Field compact optional label={words.intro} htmlFor={`${id}-intro`} hint={introHint} error={fields.question_intro}>
            <Textarea
              {...describe(`${id}-intro`, fields.question_intro, introHint)}
              rows={4}
              value={form.question_intro}
              placeholder={words.introPlaceholder}
              onChange={(event) => edit({ question_intro: event.target.value })}
              className="resize-y text-small"
            />
          </Field>
          <fieldset className="flex flex-col gap-2">
            <legend className="mb-1.5 text-small font-medium">{words.ways}</legend>
            <label className="flex min-h-11 items-center gap-2.5 text-small">
              <input type="checkbox" checked disabled className="size-[18px] shrink-0" />
              {words.byEmail}
            </label>
            {/* Without a bot nothing goes there, whatever is stored, and what is stored stays as it is. */}
            <label className="flex min-h-11 items-center gap-2.5 text-small">
              <input
                type="checkbox"
                checked={bot !== null && form.answers_by_telegram}
                disabled={bot === null}
                aria-describedby={`${id}-bot`}
                onChange={(event) => edit({ answers_by_telegram: event.target.checked })}
                className="size-[18px] shrink-0"
              />
              {words.byTelegram}
            </label>
            <span id={`${id}-bot`} className="text-xs text-muted-foreground">
              {bot ? words.bot[bot.works ? "works" : "silent"] : words.bot.none}
            </span>
          </fieldset>
        </SettingsCard>
      </div>
      {dialog}
    </form>
  );
}
