"use client";

import { CheckCircle2 } from "lucide-react";
import Link from "next/link";
import * as React from "react";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { fieldMessages } from "@/lib/admin/messages";
import type { Series, Term } from "@/lib/api/content";
import { youTubeApi, type ImportResult, type PlaylistImport as ImportBody, type PlaylistPreview } from "@/lib/api/youtube";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";
import { TermField } from "./lesson-panel";
import { Notice, type NoticeValue } from "./notice";
import { describe, Panel } from "./panel";
import { PlaylistVideos } from "./playlist-preview";
import { RadioSegmented, type RadioOption } from "./radio-segmented";
import { useAction } from "./use-action";

const copy = strings.playlist;

/** `/admin/import`: a link, what is behind it, and the series that is made of it (AdminImport artboard). */
export function PlaylistImport({ categories }: { categories: Term[] }) {
  const [url, setURL] = React.useState("");
  const [preview, setPreview] = React.useState<PlaylistPreview | null>(null);
  const [fromEnd, setFromEnd] = React.useState(false);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const [urlError, setURLError] = React.useState<string>();
  const [result, setResult] = React.useState<ImportResult | null>(null);
  const reading = useAction();
  const banner = React.useRef<HTMLDivElement>(null);

  React.useEffect(() => {
    if (result) banner.current?.focus();
  }, [result]);

  const read = () =>
    void reading.run(async () => {
      setNotice(null);
      setURLError(undefined);
      setResult(null);
      try {
        setPreview(await youTubeApi.preview(url));
        setFromEnd(false);
      } catch (error) {
        // The list of another link must not stay under this one.
        setPreview(null);
        const refused = fieldMessages(error).url;
        setURLError(refused);
        if (!refused) setNotice({ error });
      }
    });

  return (
    <>
      {result ? <Done ref={banner} result={result} /> : null}
      <section className="mt-5 rounded-lg border border-border bg-card p-[18px]">
        <form
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            read();
          }}
        >
          <Field label={copy.url} htmlFor="playlist-url" error={urlError} announceError>
            <div className="flex flex-wrap gap-2.5">
              <Input
                {...describe("playlist-url", urlError)}
                type="url"
                inputMode="url"
                dir="ltr"
                autoComplete="off"
                placeholder="https://www.youtube.com/playlist?list=…"
                className="min-w-0 flex-[1_1_240px]"
                value={url}
                onChange={(event) => setURL(event.target.value)}
              />
              <Button type="submit" variant="secondary" disabled={reading.busy}>
                {reading.busy ? copy.reading : copy.show}
              </Button>
            </div>
          </Field>
          <p className="mt-2.5 text-[13px] leading-[1.7] text-muted-foreground">{copy.note}</p>
        </form>
        <Notice value={notice} className="mt-3" />
        <p role="status" className="sr-only">
          {reading.busy ? copy.reading : preview ? copy.counts(countOf(preview.total, "video"), preview.importable) : ""}
        </p>
      </section>
      {preview ? (
        <div className="mt-5 flex flex-wrap items-start gap-5">
          <PlaylistVideos key={`videos-${preview.playlist_id}`} preview={preview} fromEnd={fromEnd} />
          {preview.existing_series ? null : (
            <Settings
              key={`settings-${preview.playlist_id}`}
              preview={preview}
              categories={categories}
              fromEnd={fromEnd}
              onFromEnd={setFromEnd}
              waiting={reading.busy}
              onDone={(done) => {
                setResult(done);
                setPreview(null);
                setURL("");
              }}
            />
          )}
        </div>
      ) : null}
    </>
  );
}

const statuses: RadioOption<Series["status"]>[] = (["ongoing", "completed"] as const).map((value) => ({
  value,
  label: strings.content.status[value],
}));
const awards: RadioOption<Series["award_type"]>[] = (["none", "certificate", "ijazah"] as const).map((value) => ({
  value,
  label: strings.content.award[value],
}));

/** «إعدادات السلسلة»: what the admin decides, and the import. */
function Settings({
  preview,
  categories,
  fromEnd,
  onFromEnd,
  waiting,
  onDone,
}: {
  preview: PlaylistPreview;
  categories: Term[];
  fromEnd: boolean;
  onFromEnd: (on: boolean) => void;
  /** Another link is being read. */
  waiting: boolean;
  onDone: (result: ImportResult) => void;
}) {
  const [form, setForm] = React.useState<Omit<ImportBody, "playlist_id" | "from_end">>({
    title: preview.title,
    category_id: "",
    status: "ongoing",
    award_type: "none",
    sync_enabled: true,
  });
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const action = useAction();
  const set = <K extends keyof typeof form>(key: K, value: (typeof form)[K]) => {
    setForm((current) => ({ ...current, [key]: value }));
    setNotice(null);
  };

  const missing = preview.importable === 0 ? copy.nothing : form.category_id === "" ? copy.chooseCategory : null;
  const start = () =>
    void action.run(async () => {
      setNotice(null);
      setFields({});
      try {
        onDone(await youTubeApi.import({ ...form, playlist_id: preview.playlist_id, from_end: fromEnd }));
      } catch (error) {
        setFields(fieldMessages(error));
        setNotice({ error });
      }
    });

  return (
    <Panel title={copy.settings} testID="playlist-settings" className="flex-[1_1_300px]">
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!missing && !waiting) start();
        }}
      >
        <Field compact label={copy.name} htmlFor="playlist-title" error={fields.title}>
          <Input
            {...describe("playlist-title", fields.title)}
            controlSize="sm"
            value={form.title}
            onChange={(event) => set("title", event.target.value)}
          />
        </Field>
        <TermField
          id="playlist-category"
          label={strings.content.category}
          prompt={strings.content.series.chooseCategory}
          hint={categories.length === 0 ? strings.content.series.noCategories : undefined}
          terms={categories}
          value={form.category_id}
          error={fields.category_id}
          onChange={(value) => set("category_id", value)}
        />
        <RadioSegmented id="playlist-status" label={copy.status} options={statuses} value={form.status} onChange={(value) => set("status", value)} />
        <RadioSegmented id="playlist-award" label={copy.award} options={awards} value={form.award_type} onChange={(value) => set("award_type", value)} />
        <SwitchLine label={copy.fromEnd} hint={copy.fromEndHint} checked={fromEnd} onChange={onFromEnd} />
        <SwitchLine label={copy.sync} hint={copy.syncHint} checked={form.sync_enabled} onChange={(on) => set("sync_enabled", on)} />
        <p className="text-[13px] leading-[1.7] text-muted-foreground">{copy.after}</p>
        <div className="flex flex-col gap-2">
          <Notice value={notice} />
          {missing ? (
            <p id="playlist-missing" className="text-[13px] font-medium text-nav-muted">
              {missing}
            </p>
          ) : null}
        </div>
        <Button
          type="submit"
          disabled={missing !== null || waiting || action.busy}
          aria-describedby={missing ? "playlist-missing" : undefined}
        >
          {action.busy ? copy.importing : copy.import(countOf(preview.importable, "adminLesson"))}
        </Button>
      </form>
    </Panel>
  );
}

/** A setting that is on or off, with the line that says what it does (AdminImport artboard). */
export function SwitchLine({
  label,
  hint,
  checked,
  disabled,
  onChange,
}: {
  label: string;
  hint: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (on: boolean) => void;
}) {
  const id = React.useId();
  return (
    <div className="flex items-center justify-between gap-3 rounded-[10px] bg-background p-3">
      <span className="flex min-w-0 flex-col">
        <span id={`${id}-label`} className="text-small font-semibold">
          {label}
        </span>
        <span id={`${id}-hint`} className="text-xs leading-[1.6] text-muted-foreground">
          {hint}
        </span>
      </span>
      <Switch
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
        aria-labelledby={`${id}-label`}
        aria-describedby={`${id}-hint`}
      />
    </div>
  );
}

/** What the import made. It takes the focus, so it is read out and the next step is one Tab away. */
const Done = React.forwardRef<HTMLDivElement, { result: ImportResult }>(({ result }, ref) => {
  const { series, imported, left_out: leftOut, without_description: bare } = result;
  return (
    <div
      ref={ref}
      tabIndex={-1}
      role="status"
      data-testid="playlist-done"
      className="mt-5 flex flex-wrap items-center gap-3.5 rounded-lg border border-sh-success/40 bg-badge-completed px-[18px] py-4 text-badge-completed-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <CheckCircle2 aria-hidden className="size-6 shrink-0" />
      <p className="min-w-0 flex-[1_1_240px] text-[15px] font-medium">
        {copy.done.lessons(imported, countOf(imported, "adminLesson"))}
        {leftOut > 0 ? copy.done.leftOut(leftOut, countOf(leftOut, "video")) : null}.{" "}
        {series.sync_enabled ? copy.done.syncOn : copy.done.syncOff}
        {bare.length > 0 ? (
          <span className="mt-1 block">
            {copy.done.withoutDescription(bare.length, countOf(bare.length, "adminLesson"), bare.join("، "))}
          </span>
        ) : null}
      </p>
      <Button asChild size="sm">
        <Link href={`/admin/series/${series.id}`}>{copy.done.open}</Link>
      </Button>
    </div>
  );
});
Done.displayName = "Done";
