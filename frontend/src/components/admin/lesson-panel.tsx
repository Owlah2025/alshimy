"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { adminMessage, fieldCode, fieldMessages } from "@/lib/admin/messages";
import { saveWithState } from "@/lib/admin/publish";
import {
  contentApi,
  type Item,
  type ItemInput,
  type PublishState,
  type Series,
  type Term,
  type VideoSource,
} from "@/lib/api/content";
import { ProblemError } from "@/lib/api/problem";
import { strings } from "@/lib/strings";
import { followSource, takesThePlace, type FilmView } from "@/lib/upload/film-view";
import { westernDigits } from "@/lib/upload/match";
import { Attachments } from "./attachments";
import { Notice, type NoticeValue } from "./notice";
import { OwnVideoField } from "./own-video-field";
import { describe, Panel, textButtonClass } from "./panel";
import { SourceSegmented } from "./source-segmented";
import { StateSelect } from "./state-select";
import { UploadField, type AutomaticFile } from "./upload-field";
import { useAction } from "./use-action";
import { useFilmView } from "./use-film-view";
import { VideoReview } from "./video-review";

const copy = strings.content.lesson;

/** Where the panel's record belongs: a series' lesson, or a standalone item with its type and علم. */
export type PanelContext =
  | { kind: "lesson"; series: Series }
  | { kind: "item"; types: Term[]; categories: Term[] };

type Form = {
  number: string;
  typeID: string;
  categoryID: string;
  slug: string;
  title: string;
  description: string;
  date: string;
  source: VideoSource;
  youtubeURL: string;
  /** undefined: as saved; null: removed; otherwise the new file. */
  audio: string | null | undefined;
  state: PublishState;
};

function today(): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Africa/Cairo" }).format(new Date());
}

function formOf(item: Item | null, context: PanelContext): Form {
  const lessons = context.kind === "lesson" ? (context.series.lessons ?? []) : [];
  return {
    number: String(item?.number ?? Math.max(0, ...lessons.map((lesson) => lesson.number ?? 0)) + 1),
    typeID: item?.item_type_id ?? "",
    categoryID: item?.category_id ?? "",
    slug: item?.slug ?? "",
    title: item?.title ?? "",
    description: item?.description ?? "",
    date: item?.recorded_at ?? today(),
    source: item?.video_source ?? "none",
    youtubeURL: item?.youtube_url ?? "",
    audio: undefined,
    state: item?.state ?? "draft",
  };
}

/** The sound that a lesson has, or will have, without a file by hand (D16). */
function automaticSound(item: Item | null, film: FilmView): AutomaticFile | null {
  const words = strings.content.ownVideo.sound;
  if (item?.own_video?.sound_url) return { text: words.video, url: item.own_video.sound_url };
  if (takesThePlace(film)) return { text: words.later, url: null };
  return film.kind === "failed" ? { text: strings.content.series.noMedia, url: null } : null;
}

/** The request for what the admin changed; everything, for a new record. `film` is ours, that the page shows. */
function changesOf(form: Form, saved: Form | null, kind: PanelContext["kind"], film: string | undefined): ItemInput | null {
  const input: ItemInput = {};
  const changed = (key: keyof Form) => !saved || form[key] !== saved[key];
  if (kind === "lesson") {
    // An emptied number goes out as one the server refuses on that field.
    if (changed("number")) input.number = /^\d{1,9}$/.test(form.number.trim()) ? Number(form.number) : -1;
  } else {
    if (changed("typeID")) input.item_type_id = form.typeID;
    if (changed("categoryID")) input.category_id = form.categoryID;
    if (saved && changed("slug")) input.slug = form.slug;
  }
  if (changed("title")) input.title = form.title;
  if (saved ? changed("description") : form.description !== "") input.description = form.description;
  if (changed("date")) input.recorded_at = form.date;
  if (changed("source") || (form.source === "youtube" && changed("youtubeURL"))) {
    input.video_source = form.source;
    if (form.source === "youtube") input.youtube_url = form.youtubeURL;
    if (saved?.source === "r2") input.own_video_asset_id = film;
  }
  if (form.audio !== undefined) input.audio_asset_id = form.audio;
  return Object.keys(input).length > 0 ? input : null;
}

/**
 * The editing panel of a lesson (AdminContent artboard) and of a standalone item, which has the same
 * fields with a type and علم in place of the number (BR-C1, BR-C2).
 *
 * `onSaved` gets every version the server stored, so the table beside the panel is always current.
 */
export function LessonPanel({
  context,
  item,
  onSaved,
  onSeries,
  onDeleted,
  onDirty,
  headingRef,
  className,
}: {
  context: PanelContext;
  item: Item | null;
  onSaved: (item: Item) => void;
  /** After a swap: the whole series, with both numbers changed. */
  onSeries?: (series: Series) => void;
  onDeleted: (item: Item) => void;
  onDirty: (dirty: boolean) => void;
  headingRef?: React.Ref<HTMLHeadingElement>;
  className?: string;
}) {
  const id = React.useId();
  const isLesson = context.kind === "lesson";
  const own = isLesson
    ? { ...copy, deleteBody: copy.deleteBody }
    : { ...copy, ...strings.content.item, deleteBody: copy.deleteBody };

  const [base, setBase] = React.useState(() => formOf(item, context));
  const [form, setForm] = React.useState(base);
  const [audioBusy, setAudioBusy] = React.useState(false);
  const [pdfBusy, setPDFBusy] = React.useState(false);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const [swapWith, setSwapWith] = React.useState<Item | null>(null);
  const [deleting, setDeleting] = React.useState(false);
  const [leavingFilm, setLeavingFilm] = React.useState(false);
  const action = useAction();
  const removal = useAction();
  const film = useFilmView(item);
  // «فيديو مرفوع» only opens its box. It is no edit: what is saved about the video stays as it is.
  const [ownOpen, setOwnOpen] = React.useState(film.kind !== "none");
  const source = ownOpen ? "r2" : form.source;

  const set = <K extends keyof Form>(key: K, value: Form[K]) => {
    setForm((current) => ({ ...current, [key]: value }));
    setNotice(null);
  };

  // Our film arrived while the form was open: the saved source is another one now (spec 005, FR-022).
  const savedSource = item?.video_source ?? "none";
  const savedURL = item?.youtube_url ?? "";
  React.useEffect(() => {
    if (!item) return;
    const now = { source: savedSource, youtubeURL: savedURL };
    setForm((current) => followSource(current, base, now));
    setBase((current) => ({ ...current, ...now }));
    // Only when the lesson changed. What the admin types is compared at that moment.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [savedSource, savedURL]);

  const chooseSource = (next: VideoSource) => {
    setOwnOpen(next === "r2");
    setNotice(null);
    setForm((current) => {
      if (next === "r2") return { ...current, source: base.source, youtubeURL: base.youtubeURL };
      // Back to YouTube begins with the link that the lesson had before our film.
      const before = next === "youtube" && current.youtubeURL === "" ? (item?.previous_youtube_url ?? "") : current.youtubeURL;
      return { ...current, source: next, youtubeURL: before };
    });
  };

  const edits = changesOf(form, item ? base : null, context.kind, item?.own_video?.asset_id);
  const pristine = formOf(null, context);
  const dirty =
    audioBusy ||
    pdfBusy ||
    (item
      ? edits !== null || form.state !== item.state
      : (Object.keys(pristine) as (keyof Form)[]).some((key) => form[key] !== pristine[key]));
  React.useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);

  const settle = (saved: Item) => {
    const next = formOf(saved, context);
    setBase(next);
    setForm(next);
  };

  const fail = (error: unknown) => {
    setFields(fieldMessages(error));
    setNotice({ error });
    setSwapWith(
      isLesson && fieldCode(error, "number") === "NUMBER_TAKEN"
        ? (context.series.lessons?.find((lesson) => lesson.id !== item?.id && lesson.number === Number(form.number)) ?? null)
        : null,
    );
  };

  const save = () =>
    void action.run(async () => {
      setNotice(null);
      setFields({});
      setSwapWith(null);
      let stored = item;
      // The fields are stored. If the change of state is refused after this, the form holds what was
      // stored and still asks for that state, so a second save sends only what is missing.
      const take = (saved: Item) => {
        const taken = formOf(saved, context);
        setBase(taken);
        setForm((current) => ({ ...taken, state: current.state }));
      };
      const step = (saved: Item) => {
        stored = saved;
        take(saved);
        onSaved(saved);
      };
      try {
        if (!stored) {
          const input = edits ?? {};
          step(await (isLesson ? contentApi.createLesson(context.series.id, input) : contentApi.createItem(input)));
          if (stored && form.state !== "draft") step(await contentApi.setItemState(stored, form.state));
        } else {
          await saveWithState(
            stored,
            form.state,
            edits
              ? async (record) => {
                  const saved = await contentApi.updateItem(record, edits);
                  take(saved);
                  return saved;
                }
              : null,
            (record, state) => contentApi.setItemState(record, state),
            (saved) => {
              stored = saved;
              onSaved(saved);
            },
          );
        }
        if (stored) settle(stored);
        setNotice({ ok: isLesson ? copy.saved : strings.content.item.saved });
      } catch (error) {
        fail(error);
      }
    });

  // Another source instead of our film deletes it, so it is asked first (D14).
  const instead = item?.own_video && base.source === "r2" && form.source !== "r2" ? form.source : null;
  const hasSoundFile = form.audio === undefined ? Boolean(item?.audio) : form.audio !== null;
  const submit = () => {
    if (!instead) return save();
    // The server would refuse this too, and nobody should be asked for nothing (BR-C3).
    if (form.state === "published" && instead === "none" && !hasSoundFile) {
      return fail(new ProblemError({ type: "about:blank", title: "", status: 422, code: "NO_PLAYABLE_MEDIA" }));
    }
    setLeavingFilm(true);
  };

  const swap = () =>
    void action.run(async () => {
      if (!item || !swapWith || context.kind !== "lesson") return;
      setFields({});
      try {
        const series = await contentApi.swapLessons(context.series.id, item, swapWith);
        setBase((current) => ({ ...current, number: form.number }));
        setSwapWith(null);
        setNotice({ ok: copy.swapped });
        onSeries?.(series);
      } catch (error) {
        setNotice({ error });
      }
    });

  // What the decision changed goes into the form; what the admin has typed and not saved stays.
  const decided = (saved: Item) => {
    const next = formOf(saved, context);
    setBase(next);
    setForm((current) => {
      const kept = Object.entries(current).filter(([key, value]) => value !== base[key as keyof Form]);
      return { ...next, ...Object.fromEntries(kept) };
    });
    onSaved(saved);
  };

  const uploading = audioBusy || pdfBusy;
  const title = item ? (isLesson ? copy.edit(item.number ?? 0) : strings.content.item.edit) : isLesson ? copy.create : strings.content.item.newTitle;

  return (
    <Panel ref={headingRef} title={title} className={className} testID="lesson-panel">
      {item ? <VideoReview item={item} disabled={action.busy || uploading} onDecided={decided} /> : null}
      <form
        noValidate
        className="flex flex-col gap-3.5"
        onSubmit={(event) => {
          event.preventDefault();
          if (!uploading) submit();
        }}
      >
        {context.kind === "lesson" ? (
          <div className="grid grid-cols-[80px_minmax(0,1fr)] gap-2.5">
            <Field compact label={copy.number} htmlFor={`${id}-number`}>
              <Input
                {...describe(`${id}-number`, fields.number)}
                controlSize="sm"
                inputMode="numeric"
                autoComplete="off"
                value={form.number}
                onChange={(event) => set("number", westernDigits(event.target.value))}
              />
            </Field>
            <TitleField id={id} value={form.title} error={fields.title} onChange={(value) => set("title", value)} />
            {fields.number ? (
              <p id={`${id}-number-error`} className="col-span-2 text-sm font-medium text-destructive">
                {fields.number}
                {swapWith && item ? (
                  <button type="button" className={textButtonClass} onClick={swap} disabled={action.busy}>
                    {copy.swap(swapWith.number ?? 0)}
                  </button>
                ) : null}
              </p>
            ) : null}
            {item?.follows_youtube ? <p className="col-span-2 text-[13px] text-muted-foreground">{copy.follows}</p> : null}
          </div>
        ) : (
          <>
            <TitleField id={id} value={form.title} error={fields.title} onChange={(value) => set("title", value)} />
            <div className="grid grid-cols-2 gap-2.5">
              <TermField
                id={`${id}-type`}
                label={strings.content.item.type}
                prompt={strings.content.item.chooseType}
                hint={context.types.length === 0 ? strings.content.item.noTypes : undefined}
                terms={context.types}
                value={form.typeID}
                error={fields.item_type_id}
                onChange={(value) => set("typeID", value)}
              />
              <TermField
                id={`${id}-category`}
                label={strings.content.category}
                prompt={strings.content.series.chooseCategory}
                hint={context.categories.length === 0 ? strings.content.series.noCategories : undefined}
                terms={context.categories}
                value={form.categoryID}
                error={fields.category_id}
                onChange={(value) => set("categoryID", value)}
              />
            </div>
          </>
        )}

        <SourceSegmented
          id={`${id}-source`}
          source={source}
          onSource={chooseSource}
          url={form.youtubeURL}
          onURL={(url) => set("youtubeURL", url)}
          error={fields.youtube_url ?? fields.video_source}
          audioOnlyNote={own.audioOnly}
          ownVideo={
            <OwnVideoField
              item={item}
              href={isLesson ? `/admin/series/${context.series.id}?lesson=${item?.number}` : `/admin/items/${item?.id}`}
              onRemove={() => chooseSource("none")}
            />
          }
          ownOnItsWay={takesThePlace(film)}
        />

        <UploadField
          id="lesson-audio"
          label={copy.audio}
          hint={copy.audioHint}
          kind="AUDIO"
          current={item?.audio ?? null}
          value={form.audio}
          onChange={(audio) => set("audio", audio)}
          onBusy={setAudioBusy}
          error={fields.audio_asset_id}
          automatic={automaticSound(item, film)}
        />

        {item ? (
          <Attachments
            item={item}
            onBusy={setPDFBusy}
            onChanged={(attachments) => onSaved({ ...item, attachments })}
          />
        ) : (
          <div className="flex flex-col gap-1.5">
            <span className="text-[13px] font-semibold text-nav-muted">{copy.attachments}</span>
            <p className="text-[13px] text-muted-foreground">{copy.attachmentsLater}</p>
          </div>
        )}

        <div className="grid grid-cols-2 gap-2.5">
          <Field compact label={own.date} htmlFor={`${id}-date`} error={fields.recorded_at}>
            <Input
              {...describe(`${id}-date`, fields.recorded_at)}
              type="date"
              controlSize="sm"
              className="px-2.5"
              value={form.date}
              onChange={(event) => set("date", event.target.value)}
            />
          </Field>
          <Field compact label={copy.state} htmlFor={`${id}-state`}>
            <StateSelect id={`${id}-state`} from={item?.state ?? "draft"} value={form.state} onChange={(state) => set("state", state)} />
          </Field>
        </div>

        {!isLesson && item ? (
          <Field compact label={strings.content.series.slug} htmlFor={`${id}-slug`} hint={strings.content.series.slugHint} error={fields.slug}>
            <Input {...describe(`${id}-slug`, fields.slug, strings.content.series.slugHint)} controlSize="sm" value={form.slug} onChange={(event) => set("slug", event.target.value)} />
          </Field>
        ) : null}
        <Field compact label={copy.description} htmlFor={`${id}-description`} error={fields.description}>
          <Textarea {...describe(`${id}-description`, fields.description)} rows={2} className="text-small" value={form.description} onChange={(event) => set("description", event.target.value)} />
        </Field>

        <Notice value={notice} />
        {uploading ? <p className="text-[13px] text-nav-muted">{copy.waitForUpload}</p> : null}
        <Button type="submit" disabled={action.busy || uploading}>
          {action.busy ? strings.content.saving : own.save}
        </Button>
      </form>
      {item ? (
        <Button type="button" variant="ghost" size="sm" className="text-destructive" onClick={() => setDeleting(true)}>
          {own.delete}
        </Button>
      ) : null}
      {instead ? (
        <ConfirmDialog
          open={leavingFilm}
          onOpenChange={setLeavingFilm}
          title={strings.content.ownVideo.instead.title[instead]}
          body={strings.content.ownVideo.instead.body(!hasSoundFile && Boolean(item?.own_video?.sound_url))}
          confirmLabel={strings.content.ownVideo.instead.confirm[instead]}
          cancelLabel={strings.content.cancel}
          onConfirm={() => {
            setLeavingFilm(false);
            save();
          }}
        />
      ) : null}
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={own.deleteTitle}
        body={own.deleteBody}
        confirmLabel={strings.content.delete}
        cancelLabel={strings.content.cancel}
        busy={removal.busy}
        error={removal.error ? adminMessage(removal.error) : null}
        onConfirm={() =>
          void removal.run(async () => {
            if (!item) return;
            await contentApi.deleteItem(item);
            onDirty(false);
            setDeleting(false);
            onDeleted(item);
          })
        }
      />
    </Panel>
  );
}

function TitleField({ id, value, error, onChange }: { id: string; value: string; error?: string; onChange: (value: string) => void }) {
  return (
    <Field compact label={copy.title} htmlFor={`${id}-title`} error={error}>
      <Input {...describe(`${id}-title`, error)} controlSize="sm" value={value} onChange={(event) => onChange(event.target.value)} />
    </Field>
  );
}

export function TermField({
  id,
  label,
  prompt,
  hint,
  terms,
  value,
  error,
  onChange,
}: {
  id: string;
  label: string;
  prompt: string;
  hint?: string;
  terms: Term[];
  value: string;
  error?: string;
  onChange: (id: string) => void;
}) {
  return (
    <Field compact label={label} htmlFor={id} error={error} hint={hint}>
      <Select {...describe(id, error, hint)} controlSize="sm" value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="" disabled>
          {prompt}
        </option>
        {terms.map((term) => (
          <option key={term.id} value={term.id}>
            {term.name}
          </option>
        ))}
      </Select>
    </Field>
  );
}
