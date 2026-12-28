"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { adminMessage, fieldMessages } from "@/lib/admin/messages";
import { saveWithState } from "@/lib/admin/publish";
import { contentApi, type PublishState, type Series, type SeriesInput, type Term } from "@/lib/api/content";
import { strings } from "@/lib/strings";
import { TermField } from "./lesson-panel";
import { Notice, type NoticeValue } from "./notice";
import { describe, Panel } from "./panel";
import { StateSelect } from "./state-select";
import { UploadField } from "./upload-field";
import { useAction } from "./use-action";

const copy = strings.content.series;

type Form = {
  title: string;
  category_id: string;
  description: string;
  status: Series["status"];
  award_type: Series["award_type"];
  slug: string;
  cover_asset_id: string | null | undefined;
  matn_asset_id: string | null | undefined;
  state: PublishState;
};

function formOf(series: Series | null): Form {
  return {
    title: series?.title ?? "",
    category_id: series?.category_id ?? "",
    description: series?.description ?? "",
    status: series?.status ?? "ongoing",
    award_type: series?.award_type ?? "none",
    slug: series?.slug ?? "",
    cover_asset_id: undefined,
    matn_asset_id: undefined,
    state: series?.state ?? "draft",
  };
}

/** The series' own fields, as a panel of the editor and as the whole of the new-series page. */
export function SeriesForm({
  series,
  categories,
  examOpen = false,
  onSaved,
  onDeleted,
  onDirty,
  headingRef,
  className,
}: {
  series: Series | null;
  categories: Term[];
  examOpen?: boolean;
  onSaved: (series: Series) => void;
  onDeleted?: () => void;
  onDirty: (dirty: boolean) => void;
  headingRef?: React.Ref<HTMLHeadingElement>;
  className?: string;
}) {
  const id = React.useId();
  const [form, setForm] = React.useState(() => formOf(series));
  const [busyFiles, setBusyFiles] = React.useState({ cover: false, matn: false });
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const [deleting, setDeleting] = React.useState(false);
  const action = useAction();
  const removal = useAction();

  const set = <K extends keyof Form>(key: K, value: Form[K]) => {
    setForm((current) => ({ ...current, [key]: value }));
    setNotice(null);
  };

  const saved = formOf(series);
  const edits: SeriesInput = {};
  for (const key of ["title", "category_id", "description", "status", "award_type", "slug", "cover_asset_id", "matn_asset_id"] as const) {
    if (form[key] !== saved[key]) (edits as Record<string, unknown>)[key] = form[key];
  }
  const edited = Object.keys(edits).length > 0;
  const uploading = busyFiles.cover || busyFiles.matn;
  const dirty = edited || uploading || form.state !== saved.state;
  React.useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);

  const save = () =>
    void action.run(async () => {
      setNotice(null);
      setFields({});
      try {
        if (!series) {
          const created = await contentApi.createSeries(edits);
          onDirty(false);
          onSaved(created);
          return;
        }
        const stored = await saveWithState(
          series,
          form.state,
          edited
            ? async (record) => {
                const saved = await contentApi.updateSeries(record, edits);
                // Stored. A refused change of state after this must not send these fields again.
                setForm((current) => ({ ...formOf(saved), state: current.state }));
                return saved;
              }
            : null,
          (record, state) => contentApi.setSeriesState(record, state),
          (step) => onSaved(step),
        );
        setForm(formOf(stored));
        setNotice({ ok: copy.saved });
      } catch (error) {
        setFields(fieldMessages(error));
        setNotice({ error });
      }
    });

  return (
    <Panel ref={headingRef} title={copy.details} className={className} testID="series-form">
      <form
        noValidate
        className="flex flex-col gap-3.5"
        onSubmit={(event) => {
          event.preventDefault();
          if (!uploading) save();
        }}
      >
        <Field compact label={copy.title} htmlFor={`${id}-title`} error={fields.title}>
          <Input {...describe(`${id}-title`, fields.title)} controlSize="sm" value={form.title} onChange={(event) => set("title", event.target.value)} />
        </Field>
        <TermField
          id={`${id}-category`}
          label={strings.content.category}
          prompt={copy.chooseCategory}
          hint={categories.length === 0 ? copy.noCategories : undefined}
          terms={categories}
          value={form.category_id}
          error={fields.category_id}
          onChange={(value) => set("category_id", value)}
        />
        <Field compact label={copy.description} htmlFor={`${id}-description`} error={fields.description}>
          <Textarea {...describe(`${id}-description`, fields.description)} rows={3} className="text-small" value={form.description} onChange={(event) => set("description", event.target.value)} />
        </Field>
        <div className="grid grid-cols-2 gap-2.5">
          <Field compact label={copy.status} htmlFor={`${id}-status`}>
            <Select id={`${id}-status`} controlSize="sm" value={form.status} onChange={(event) => set("status", event.target.value as Form["status"])}>
              {(["ongoing", "completed"] as const).map((status) => (
                <option key={status} value={status}>
                  {strings.content.status[status]}
                </option>
              ))}
            </Select>
          </Field>
          <Field compact label={copy.award} htmlFor={`${id}-award`}>
            <Select id={`${id}-award`} controlSize="sm" value={form.award_type} onChange={(event) => set("award_type", event.target.value as Form["award_type"])}>
              {(["none", "certificate", "ijazah"] as const).map((award) => (
                <option key={award} value={award}>
                  {strings.content.award[award]}
                </option>
              ))}
            </Select>
          </Field>
        </div>
        {/* Said before it is saved: from then on nobody can begin the exam (FR-024). */}
        <p aria-live="polite" className="rounded-md bg-badge-ongoing px-3 py-2.5 text-[13px] text-badge-ongoing-foreground empty:sr-only">
          {examOpen && saved.status === "completed" && form.status === "ongoing" ? strings.examBuilder.seriesReopened : null}
        </p>
        {series ? (
          <>
            <UploadField
              id="series-cover"
              label={copy.cover}
              hint={copy.coverHint}
              kind="IMAGE"
              current={series.cover}
              value={form.cover_asset_id}
              onChange={(asset) => set("cover_asset_id", asset)}
              onBusy={(busy) => setBusyFiles((files) => ({ ...files, cover: busy }))}
              error={fields.cover_asset_id}
            />
            <UploadField
              id="series-matn"
              label={copy.matn}
              hint={copy.matnHint}
              kind="DOCUMENT"
              current={series.matn}
              value={form.matn_asset_id}
              onChange={(asset) => set("matn_asset_id", asset)}
              onBusy={(busy) => setBusyFiles((files) => ({ ...files, matn: busy }))}
              error={fields.matn_asset_id}
            />
            <Field compact label={copy.slug} htmlFor={`${id}-slug`} hint={copy.slugHint} error={fields.slug}>
              <Input {...describe(`${id}-slug`, fields.slug, copy.slugHint)} controlSize="sm" value={form.slug} onChange={(event) => set("slug", event.target.value)} />
            </Field>
            <Field compact label={copy.state} htmlFor={`${id}-state`}>
              <StateSelect id={`${id}-state`} from={series.state} value={form.state} onChange={(state) => set("state", state)} />
            </Field>
          </>
        ) : null}
        <Notice value={notice} />
        {uploading ? <p className="text-[13px] text-nav-muted">{strings.content.lesson.waitForUpload}</p> : null}
        <Button type="submit" disabled={action.busy || uploading}>
          {action.busy ? strings.content.saving : series ? copy.save : copy.create}
        </Button>
      </form>
      {series && onDeleted ? (
        <>
          <Button type="button" variant="ghost" size="sm" className="text-destructive" onClick={() => setDeleting(true)}>
            {copy.delete}
          </Button>
          <ConfirmDialog
            open={deleting}
            onOpenChange={setDeleting}
            title={copy.deleteTitle}
            body={copy.deleteBody(series.lesson_count)}
            confirmLabel={strings.content.delete}
            cancelLabel={strings.content.cancel}
            busy={removal.busy}
            error={removal.error ? adminMessage(removal.error) : null}
            onConfirm={() =>
              void removal.run(async () => {
                await contentApi.deleteSeries(series);
                onDirty(false);
                onDeleted();
              })
            }
          />
        </>
      ) : null}
    </Panel>
  );
}
