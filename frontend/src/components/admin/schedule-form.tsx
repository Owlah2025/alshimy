"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { fieldMessages } from "@/lib/admin/messages";
import { scheduleApi, type ScheduleEntry, type ScheduleInput } from "@/lib/api/schedule";
import { strings } from "@/lib/strings";
import { Notice, type NoticeValue } from "./notice";
import { describe, Panel } from "./panel";
import { useAction } from "./use-action";

const copy = strings.settings.schedule;

/** A series an entry can lead to. */
export type SeriesChoice = { id: string; title: string };

function formOf(entry: ScheduleEntry | null): ScheduleInput {
  return {
    weekday: entry?.weekday ?? 1,
    time_text: entry?.time_text ?? "",
    title: entry?.title ?? "",
    series_id: entry?.series?.id ?? "",
    note: entry?.note ?? "",
    active: entry?.active ?? true,
    notice: entry?.notice ?? "",
    notice_until: entry?.notice_until ?? "",
    cancelled: entry?.cancelled ?? false,
  };
}

/** One weekly lesson: its day, time and title, where it leads, and a notice that ends by itself (FR-028). */
export function ScheduleForm({
  entry,
  series,
  onSaved,
  onCancel,
  onDirty,
}: {
  /** null for a new lesson. */
  entry: ScheduleEntry | null;
  /** The public series. */
  series: SeriesChoice[];
  onSaved: (entry: ScheduleEntry) => void;
  onCancel: () => void;
  onDirty: (dirty: boolean) => void;
}) {
  const id = React.useId();
  const saved = formOf(entry);
  const [form, setForm] = React.useState(saved);
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const action = useAction();
  const heading = React.useRef<HTMLHeadingElement>(null);
  React.useEffect(() => heading.current?.focus(), []);

  const dirty = (Object.keys(form) as (keyof ScheduleInput)[]).some((key) => form[key] !== saved[key]);
  React.useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);

  const set = <K extends keyof ScheduleInput>(key: K, value: ScheduleInput[K]) => {
    setForm((current) => ({ ...current, [key]: value }));
    setNotice(null);
  };
  /** The props every box shares, under its server name. */
  const bind = (name: "time_text" | "title" | "note" | "notice" | "notice_until", hint?: string) => ({
    ...describe(`${id}-${name}`, fields[name], hint),
    value: form[name],
    onChange: (event: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => set(name, event.target.value),
  });

  const save = () =>
    void action.run(async () => {
      setNotice(null);
      setFields({});
      // Emptying the text of a notice takes the notice away, with the day it had.
      const input = form.notice.trim() === "" && form.notice_until === saved.notice_until ? { ...form, notice_until: "" } : form;
      try {
        onSaved(await (entry ? scheduleApi.update(entry, input) : scheduleApi.create(input)));
      } catch (error) {
        setFields(fieldMessages(error));
        setNotice({ error });
      }
    });

  // The series the entry already has stays on offer when visitors cannot open it.
  const kept = entry?.series && !series.some(({ id }) => id === entry.series?.id) ? entry.series : null;
  const seriesHint = kept && form.series_id === kept.id ? copy.seriesNotPublic : copy.seriesHint;

  return (
    <Panel ref={heading} title={entry ? copy.edit : copy.add} testID="schedule-form">
      <form
        noValidate
        className="flex flex-col gap-3.5"
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
      >
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 sm:gap-2.5">
          <Field compact label={copy.day} htmlFor={`${id}-weekday`} error={fields.weekday}>
            <Select {...describe(`${id}-weekday`, fields.weekday)} controlSize="sm" value={form.weekday} onChange={(event) => set("weekday", Number(event.target.value))}>
              {strings.public.weekdays.map((day, index) => (
                <option key={day} value={index + 1}>
                  {day}
                </option>
              ))}
            </Select>
          </Field>
          <Field compact label={copy.time} htmlFor={`${id}-time_text`} hint={copy.timeHint} error={fields.time_text}>
            <Input controlSize="sm" {...bind("time_text", copy.timeHint)} />
          </Field>
        </div>
        <Field compact label={copy.title} htmlFor={`${id}-title`} error={fields.title}>
          <Input controlSize="sm" {...bind("title")} />
        </Field>
        <Field compact optional label={copy.series} htmlFor={`${id}-series_id`} hint={seriesHint} error={fields.series_id}>
          <Select {...describe(`${id}-series_id`, fields.series_id, seriesHint)} controlSize="sm" value={form.series_id} onChange={(event) => set("series_id", event.target.value)}>
            <option value="">{copy.noSeries}</option>
            {[...(kept ? [kept] : []), ...series].map((choice) => (
              <option key={choice.id} value={choice.id}>
                {choice.title}
              </option>
            ))}
          </Select>
        </Field>
        <Field compact optional label={copy.note} htmlFor={`${id}-note`} hint={copy.noteHint} error={fields.note}>
          <Input controlSize="sm" {...bind("note", copy.noteHint)} />
        </Field>
        <SwitchRow id={`${id}-active`} label={copy.active} checked={form.active} onChange={(active) => set("active", active)} />
        <fieldset className="flex flex-col gap-3.5 rounded-[10px] border border-border p-3.5">
          <legend className="px-1.5 text-[13px] font-semibold text-nav-muted">{copy.noticeGroup}</legend>
          <SwitchRow id={`${id}-cancelled`} label={copy.cancelled} checked={form.cancelled} onChange={(cancelled) => set("cancelled", cancelled)} />
          <Field compact label={copy.notice} htmlFor={`${id}-notice`} hint={copy.noticeHint} error={fields.notice}>
            <Textarea rows={2} className="text-small" {...bind("notice", copy.noticeHint)} />
          </Field>
          <Field compact label={copy.until} htmlFor={`${id}-notice_until`} hint={copy.untilHint} error={fields.notice_until}>
            <Input type="date" controlSize="sm" className="px-2.5" {...bind("notice_until", copy.untilHint)} />
          </Field>
        </fieldset>
        <Notice value={notice} />
        <div className="flex flex-wrap gap-2">
          <Button type="submit" size="sm" disabled={action.busy}>
            {action.busy ? strings.content.saving : strings.content.save}
          </Button>
          <Button type="button" variant="secondary" size="sm" onClick={onCancel}>
            {strings.content.cancel}
          </Button>
        </div>
      </form>
    </Panel>
  );
}

function SwitchRow({ id, label, checked, onChange }: { id: string; label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <div className="flex min-h-11 items-center justify-between gap-2.5">
      <span id={id} className="text-small font-semibold">
        {label}
      </span>
      <Switch aria-labelledby={id} checked={checked} onCheckedChange={onChange} />
    </div>
  );
}
