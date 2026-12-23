"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { fieldMessages } from "@/lib/admin/messages";
import { ownPath } from "@/lib/admin/own-path";
import { promosApi, type Promo, type PromoInput } from "@/lib/api/promos";
import { todayInCairo } from "@/lib/formatters/relative-day";
import { strings } from "@/lib/strings";
import { Notice, type NoticeValue } from "./notice";
import { describe, Panel } from "./panel";
import { UploadField } from "./upload-field";
import { useAction } from "./use-action";

const copy = strings.promos;

type Form = Omit<PromoInput, "image_asset_id">;

function formOf(promo: Promo | null): Form {
  return {
    title: promo?.title ?? "",
    subtitle: promo?.subtitle ?? "",
    link: promo?.link ?? "",
    button_label: promo?.button_label ?? "",
    starts_on: promo?.starts_on ?? todayInCairo(),
    ends_on: promo?.ends_on ?? "",
  };
}

/** One announcement: its words and picture, where its button leads, and its days (FR-032). */
export function PromoForm({
  promo,
  onSaved,
  onCancel,
  onDirty,
}: {
  /** null for a new one. */
  promo: Promo | null;
  onSaved: (promo: Promo) => void;
  onCancel: () => void;
  onDirty: (dirty: boolean) => void;
}) {
  const id = React.useId();
  const [saved] = React.useState(() => formOf(promo));
  const [form, setForm] = React.useState(saved);
  /** undefined while the picture stays as it is. */
  const [image, setImage] = React.useState<string | null | undefined>(undefined);
  const [uploading, setUploading] = React.useState(false);
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const action = useAction();
  const heading = React.useRef<HTMLHeadingElement>(null);
  React.useEffect(() => heading.current?.focus(), []);

  const dirty = uploading || image !== undefined || (Object.keys(form) as (keyof Form)[]).some((key) => form[key] !== saved[key]);
  React.useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);

  /** The props every box shares, under its server name. */
  const bind = (name: keyof Form, hint?: string) => ({
    ...describe(`${id}-${name}`, fields[name], hint),
    value: form[name],
    onChange: (event: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      const { value } = event.target;
      setForm((current) => ({ ...current, [name]: value }));
      setNotice(null);
    },
  });

  const save = () =>
    void action.run(async () => {
      setNotice(null);
      setFields({});
      const input: PromoInput = { ...form, link: ownPath(form.link, window.location.origin), image_asset_id: image };
      try {
        onSaved(await (promo ? promosApi.update(promo, input) : promosApi.create(input)));
      } catch (error) {
        setFields(fieldMessages(error));
        setNotice({ error });
      }
    });

  return (
    <Panel ref={heading} title={promo ? copy.edit : copy.add} testID="promo-form">
      <form
        noValidate
        className="flex flex-col gap-3.5"
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
      >
        <Field compact label={copy.fields.title} htmlFor={`${id}-title`} error={fields.title}>
          <Input controlSize="sm" {...bind("title")} />
        </Field>
        <Field compact optional label={copy.fields.subtitle} htmlFor={`${id}-subtitle`} error={fields.subtitle}>
          <Textarea rows={2} className="text-small" {...bind("subtitle")} />
        </Field>
        <UploadField
          id="promo-image"
          label={copy.fields.image}
          hint={copy.imageHint}
          kind="IMAGE"
          current={promo?.image ?? null}
          value={image}
          onChange={(asset) => {
            setImage(asset);
            setNotice(null);
          }}
          onBusy={setUploading}
          error={fields.image_asset_id}
        />
        <Field compact label={copy.fields.link} htmlFor={`${id}-link`} hint={copy.linkHint} error={fields.link}>
          <Input controlSize="sm" dir="ltr" inputMode="url" autoComplete="off" {...bind("link", copy.linkHint)} />
        </Field>
        <Field compact optional label={copy.fields.button} htmlFor={`${id}-button_label`} error={fields.button_label}>
          <Input controlSize="sm" placeholder={strings.public.promo.details} {...bind("button_label")} />
        </Field>
        <div className="grid grid-cols-1 gap-3.5 min-[360px]:grid-cols-2 min-[360px]:gap-2.5">
          <Field compact label={copy.fields.from} htmlFor={`${id}-starts_on`} error={fields.starts_on}>
            <Input type="date" controlSize="sm" className="px-2.5" {...bind("starts_on")} />
          </Field>
          <Field compact label={copy.fields.to} htmlFor={`${id}-ends_on`} error={fields.ends_on}>
            <Input type="date" controlSize="sm" className="px-2.5" {...bind("ends_on")} />
          </Field>
        </div>
        <div>
          <Notice value={notice} className="mb-3.5" />
          <div className="flex flex-wrap gap-2">
            <Button type="submit" size="sm" disabled={action.busy || uploading}>
              {action.busy ? strings.content.saving : strings.content.save}
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={onCancel}>
              {strings.content.cancel}
            </Button>
          </div>
        </div>
      </form>
    </Panel>
  );
}
