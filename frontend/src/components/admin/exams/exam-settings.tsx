"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { fieldMessages } from "@/lib/admin/messages";
import { examsApi, type Exam, type ExamSettings as Settings } from "@/lib/api/admin-exams";
import { pointsToPass } from "@/lib/exams/question-form";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";
import { westernDigits } from "@/lib/upload/match";
import { cn } from "@/lib/utils";
import { Notice, type NoticeValue } from "../notice";

const words = strings.examBuilder.settings;

const SHORTEST = 1;
const LONGEST = 180;
const MOST_ATTEMPTS = 20;
/** The pass marks of the artboard. */
const PASS = [60, 70, 80, 90];
/** How long the page waits for the next press on «+» before it saves. */
const PAUSE_MS = 600;

const hintClass = "text-[13px] leading-[1.6] text-muted-foreground";

/** The settings of the AdminExam artboard. Each is saved by itself and holds for the attempts that begin after it (BR-E10). */
export function ExamSettings({ exam, act, onDelete }: { exam: Exam; act: (change: (exam: Exam) => Promise<Exam>) => Promise<Exam>; onDelete: () => void }) {
  const id = React.useId();
  /** What was chosen and is on its way. */
  const [wanted, setWanted] = React.useState<Partial<Settings>>({});
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const settings = { ...exam.settings, ...wanted };

  const save = (change: Partial<Settings>) => {
    setWanted((current) => ({ ...current, ...change }));
    setNotice(null);
    setFields({});
    act((current) => examsApi.change(current.id, current.version, change))
      .then(
        () => setNotice({ ok: words.saved }),
        (error: unknown) => {
          setFields(fieldMessages(error));
          setNotice({ error });
        },
      )
      .finally(() =>
        // A later choice of the same setting is still on its way.
        setWanted((current) => Object.fromEntries(Object.entries(current).filter(([name, value]) => change[name as keyof Settings] !== value))),
      );
  };

  return (
    <aside aria-label={words.aria} className="flex min-w-0 flex-[1_1_320px] flex-col gap-4 rounded-lg border border-border bg-card p-[18px]">
      <div>
        <h2 className="font-body text-lg font-semibold text-heading">{words.title}</h2>
        <p className={cn(hintClass, "mt-1")}>{words.when}</p>
      </div>
      <Notice value={notice} />

      <Duration saved={exam.settings.duration_min} error={fields.duration_min} onChange={(duration_min) => save({ duration_min })} />

      <div className="grid grid-cols-2 gap-2.5">
        <Field compact label={words.attempts} htmlFor="exam-attempts" error={fields.max_attempts}>
          <Select
            id="exam-attempts"
            controlSize="sm"
            value={settings.max_attempts ?? ""}
            onChange={(event) => save({ max_attempts: Number(event.target.value) })}
          >
            {settings.max_attempts === null ? (
              <option value="" disabled>
                {words.choose}
              </option>
            ) : null}
            {Array.from({ length: MOST_ATTEMPTS }, (_, i) => i + 1).map((count) => (
              <option key={count} value={count}>
                {countOf(count, "attempt")}
              </option>
            ))}
          </Select>
        </Field>
        <Field compact label={words.pass} htmlFor={`${id}-pass`} error={fields.pass_pct}>
          <Select id={`${id}-pass`} controlSize="sm" value={settings.pass_pct} onChange={(event) => save({ pass_pct: Number(event.target.value) })}>
            {[...new Set([...PASS, settings.pass_pct])]
              .sort((a, b) => a - b)
              .map((pass) => (
                <option key={pass} value={pass}>
                  {pass}%
                </option>
              ))}
          </Select>
        </Field>
      </div>
      {exam.any_revealed ? <p className={hintClass}>{words.seen}</p> : null}

      <p className="flex justify-between gap-3 rounded-md bg-background px-3 py-2.5 text-small" data-testid="exam-total">
        <span>{words.total(countOf(exam.points, "point"))}</span>
        {exam.points > 0 ? <span className="font-semibold">{words.passFrom(pointsToPass(settings.pass_pct, exam.points))}</span> : null}
      </p>

      <fieldset className="flex min-w-0 flex-col gap-1.5">
        <legend className="mb-1.5 text-[13px] font-semibold text-nav-muted">{words.reveal}</legend>
        {(["final", "each"] as const).map((reveal) => {
          const on = settings.reveal === reveal;
          return (
            <label
              key={reveal}
              className={cn(
                "relative flex min-h-11 cursor-pointer items-center gap-2.5 rounded-md border px-3 py-2 text-small has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring",
                on ? "border-primary bg-badge-category text-badge-category-foreground" : "border-border bg-card",
              )}
            >
              <input
                type="radio"
                name={`${id}-reveal`}
                value={reveal}
                checked={on}
                onChange={() => save({ reveal })}
                className="absolute inset-0 size-full cursor-pointer opacity-0"
              />
              <span aria-hidden className={cn("flex size-[18px] shrink-0 items-center justify-center rounded-full border-2", on ? "border-primary" : "border-input")}>
                {on ? <span className="size-2 rounded-full bg-primary" /> : null}
              </span>
              {words.reveals[reveal]}
            </label>
          );
        })}
        {settings.reveal === "each" ? <p className={hintClass}>{words.revealEach}</p> : null}
      </fieldset>

      <div>
        <div className="flex min-h-11 items-center justify-between gap-2.5">
          <span id={`${id}-shuffle`} className="text-small font-medium">
            {words.shuffle}
          </span>
          <Switch checked={settings.shuffle} onCheckedChange={(shuffle) => save({ shuffle })} aria-labelledby={`${id}-shuffle`} />
        </div>
        {settings.shuffle ? null : <p className={hintClass}>{words.inOrder}</p>}
      </div>

      <p className="rounded-[10px] bg-badge-ongoing p-3 text-[13px] leading-[1.7] text-foreground">
        <strong className="font-semibold text-badge-ongoing-foreground">{words.essays}</strong> {words.essaysBody}
        <br />
        {words.award}
      </p>

      {exam.attempts === 0 ? (
        <Button type="button" variant="ghost" size="sm" className="text-destructive" onClick={onDelete}>
          {words.remove}
        </Button>
      ) : null}
    </aside>
  );
}

/** Minutes with «−» and «+» as drawn, and a field between them: 180 presses are no way to three hours. */
function Duration({ saved, error, onChange }: { saved: number | null; error?: string; onChange: (minutes: number) => void }) {
  const [text, setText] = React.useState(saved === null ? "" : String(saved));
  const [refused, setRefused] = React.useState(false);
  const waiting = React.useRef<number | null>(null);
  const sent = React.useRef(saved);
  const minutes = Number(westernDigits(text.trim()));
  const known = text.trim() !== "" && Number.isInteger(minutes) && minutes >= SHORTEST && minutes <= LONGEST;

  const send = (value: number) => {
    if (waiting.current !== null) window.clearTimeout(waiting.current);
    waiting.current = null;
    if (value === sent.current) return;
    sent.current = value;
    onChange(value);
  };
  // What was pressed a moment before the page goes away is saved too.
  const last = React.useRef<() => void>(() => undefined);
  React.useEffect(() => {
    last.current = () => {
      if (waiting.current !== null && known) send(minutes);
    };
  });
  React.useEffect(() => () => last.current(), []);

  const step = (by: number) => {
    const next = Math.min(LONGEST, Math.max(SHORTEST, (known ? minutes : 0) + by));
    setText(String(next));
    setRefused(false);
    if (waiting.current !== null) window.clearTimeout(waiting.current);
    waiting.current = window.setTimeout(() => send(next), PAUSE_MS);
  };
  const leave = () => {
    if (text.trim() === "" && sent.current === null) return;
    setRefused(!known);
    if (known) send(minutes);
  };
  const button = "border-input bg-card text-lg";
  const message = refused ? strings.content.fields.INVALID_VALUE : error;

  return (
    <Field compact label={words.duration} htmlFor="exam-duration" hint={known ? undefined : words.durationHint} error={message}>
      <div className="flex items-center gap-2">
        <Button type="button" variant="secondary" size="icon" className={button} aria-label={words.less} onClick={() => step(-1)}>
          <span aria-hidden>−</span>
        </Button>
        <span className="flex items-center gap-1.5 text-base font-semibold">
          <Input
            id="exam-duration"
            controlSize="sm"
            inputMode="numeric"
            aria-invalid={message ? true : undefined}
            aria-describedby={message ? "exam-duration-error" : known ? undefined : "exam-duration-hint"}
            className="w-16 px-1 text-center text-base font-semibold"
            value={text}
            onChange={(event) => {
              setText(event.target.value);
              setRefused(false);
            }}
            onBlur={leave}
            onKeyDown={(event) => {
              if (event.key === "Enter") leave();
            }}
          />
          <span aria-hidden>{words.minutes(known ? minutes : 0)}</span>
        </span>
        <Button type="button" variant="secondary" size="icon" className={button} aria-label={words.more} onClick={() => step(1)}>
          <span aria-hidden>+</span>
        </Button>
      </div>
    </Field>
  );
}
