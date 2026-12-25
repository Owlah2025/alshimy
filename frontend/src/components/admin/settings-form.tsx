"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { siteConfig } from "@/config/site";
import { fieldMessages } from "@/lib/admin/messages";
import { settingsApi, type SiteSettings, type SiteSettingsInput } from "@/lib/api/settings";
import { refreshSiteSettings } from "@/lib/api/settings-actions";
import { strings } from "@/lib/strings";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { Notice, type NoticeValue } from "./notice";
import { describe, textButtonClass } from "./panel";
import { SettingsCard, SettingsHeader } from "./settings-tabs";
import { useAction } from "./use-action";

const copy = strings.settings;

/** A field as the form holds it: one that is not set is an empty box. */
type Form = { [K in keyof SiteSettingsInput]: string };

/** The texts and links as a whole: the settings are saved as one record, also by «الأسئلة». */
export function formOf(settings: SiteSettings): Form {
  const { site_name, sheikh_name, sheikh_short_name, mosque_line, about_text } = settings;
  return {
    site_name,
    sheikh_name,
    sheikh_short_name,
    mosque_line,
    about_text,
    mosque_name: settings.mosque_name ?? "",
    mosque_address: settings.mosque_address ?? "",
    mosque_map_url: settings.mosque_map_url ?? "",
    sheikh_role_line: settings.sheikh_role_line ?? "",
    youtube_url: settings.youtube_url ?? "",
    facebook_url: settings.facebook_url ?? "",
    telegram_url: settings.telegram_url ?? "",
    telegram_bot_url: settings.telegram_bot_url ?? "",
  };
}

/** The fields of عام that the site leaves out while they are empty (spec 003, D10). */
const optionalFields = ["mosque_name", "mosque_address", "mosque_map_url", "sheikh_role_line"] as const;
const channelFields = ["youtube_url", "facebook_url", "telegram_url", "telegram_bot_url"] as const;

/** عام and القنوات: two views of the one settings record, saved by the button in the page's head. */
export function SettingsForm({
  tab,
  initial,
  youTubeConnected = false,
}: {
  tab: "general" | "channels";
  initial: SiteSettings;
  /** Whether the site has a key for YouTube, for القنوات. */
  youTubeConnected?: boolean;
}) {
  const router = useRouter();
  const id = React.useId();
  const [stored, setStored] = React.useState(initial);
  const [form, setForm] = React.useState(() => formOf(initial));
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const action = useAction();
  const { setDirty, leave, dialog } = useLeaveGuard();

  const saved = formOf(stored);
  const dirty = (Object.keys(form) as (keyof Form)[]).some((key) => form[key] !== saved[key]);
  React.useEffect(() => setDirty(dirty), [dirty, setDirty]);

  const aboutHint = saved.about_text ? undefined : copy.aboutHidden;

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
      try {
        const next = await settingsApi.save(stored.version, form);
        setStored(next);
        setForm(formOf(next));
        // Saved either way: without this the pages catch up within a minute.
        await refreshSiteSettings().catch(() => undefined);
        setNotice({ ok: copy.saved });
      } catch (error) {
        setFields(fieldMessages(error));
        setNotice({ error });
      }
    });

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
    >
      <SettingsHeader
        active={tab}
        onNavigate={(href) => leave(() => router.push(href))}
        actions={
          <Button type="submit" size="sm" disabled={action.busy} className="text-small">
            {action.busy ? strings.content.saving : copy.save}
          </Button>
        }
      />
      <Notice value={notice} className="mt-3.5" />
      <div className="mt-[18px] max-w-[760px]">
        <SettingsCard label={copy.tabs[tab]}>
          {tab === "general" ? (
            <>
              {(["site_name", "sheikh_name", "sheikh_short_name", "mosque_line"] as const).map((name) => (
                <Field key={name} compact label={copy.labels[name]} htmlFor={`${id}-${name}`} hint={copy.hints[name]} error={fields[name]}>
                  <Input controlSize="sm" {...bind(name, copy.hints[name])} />
                </Field>
              ))}
              {optionalFields.map((name) => {
                const hint = saved[name] ? copy.hints[name] : copy.emptyHidden;
                return (
                  <Field key={name} compact optional label={copy.labels[name]} htmlFor={`${id}-${name}`} hint={hint} error={fields[name]}>
                    {name === "mosque_map_url" ? (
                      <Input type="url" inputMode="url" dir="ltr" controlSize="sm" placeholder="https://" className="text-end" {...bind(name, hint)} />
                    ) : (
                      <Input controlSize="sm" {...bind(name, hint)} />
                    )}
                  </Field>
                );
              })}
              <Field compact label={copy.domain} htmlFor={`${id}-domain`} hint={copy.domainHint}>
                <Input
                  {...describe(`${id}-domain`, undefined, copy.domainHint)}
                  controlSize="sm"
                  readOnly
                  dir="ltr"
                  value={new URL(siteConfig.url).host}
                  className="bg-background text-end"
                />
              </Field>
              <Field compact label={copy.labels.about_text} htmlFor={`${id}-about_text`} hint={aboutHint} error={fields.about_text}>
                <Textarea rows={4} placeholder={copy.aboutPlaceholder} className="resize-y text-small" {...bind("about_text", aboutHint)} />
              </Field>
              <div className="flex items-center justify-between gap-2.5 rounded-md border border-border px-3 py-1.5">
                <div>
                  <p className="text-small font-semibold">{copy.images}</p>
                  <p className="text-xs text-muted-foreground">{copy.imagesNote}</p>
                </div>
                <button type="button" disabled className={textButtonClass}>
                  {copy.upload}
                </button>
              </div>
            </>
          ) : (
            <>
              {channelFields.map((name) => {
                const found = name === "youtube_url" && youTubeConnected && stored.youtube_channel !== null;
                const hint = !saved[name]
                  ? copy.linkHidden
                  : name === "youtube_url"
                    ? copy.youTubeLine[!youTubeConnected ? "not_connected" : found ? "found" : (stored.youtube_channel_problem ?? "waiting")]
                    : copy.linkOnly;
                return (
                  <Field
                    key={name}
                    compact
                    label={copy.labels[name]}
                    htmlFor={`${id}-${name}`}
                    hint={hint}
                    goodNews={found}
                    error={fields[name]}
                  >
                    <Input type="url" inputMode="url" dir="ltr" controlSize="sm" placeholder="https://" className="text-end" {...bind(name, hint)} />
                  </Field>
                );
              })}
              <p className="rounded-md bg-sh-navy-50 p-3 text-[13px] leading-[1.7] text-sh-navy-700 dark:bg-secondary dark:text-primary">
                {copy.channelsNote}
              </p>
            </>
          )}
        </SettingsCard>
      </div>
      {dialog}
    </form>
  );
}
