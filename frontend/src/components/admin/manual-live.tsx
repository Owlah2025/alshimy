"use client";

import { ExternalLink } from "lucide-react";
import * as React from "react";
import { FacebookFrame } from "@/components/player/facebook-frame";
import { useSite } from "@/components/site-provider";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { fieldCode, fieldMessages } from "@/lib/admin/messages";
import { liveApi, platforms, type ManualInput, type ManualStream, type Platform } from "@/lib/api/admin-live";
import { ProblemError } from "@/lib/api/problem";
import type { LiveStream } from "@/lib/api/public-types";
import { clockInCairo } from "@/lib/formatters/relative-day";
import { since } from "@/lib/formatters/since";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { Notice, type NoticeValue } from "./notice";
import { describe, Panel, textButtonClass } from "./panel";
import { RadioSegmented, type RadioOption } from "./radio-segmented";
import { useAction } from "./use-action";
import { useNow } from "./use-now";

const copy = strings.liveScreen;

const waysToShow: RadioOption<LiveStream["show_as"]>[] = (["player", "card"] as const).map((value) => ({ value, label: copy.showAs[value] }));

/**
 * «تشغيل البث يدويًا» (Admin artboard, live tab; D6): a link that goes on the front page until somebody stops it,
 * and six hours at the most. While one is on, any admin sees it here and can stop it, and nobody starts another.
 */
export function ManualLive({
  on,
  onStarted,
  onStopped,
}: {
  on: ManualStream | null;
  onStarted: (stream: ManualStream) => void;
  onStopped: (status: Awaited<ReturnType<typeof liveApi.stop>>) => void;
}) {
  const [platform, setPlatform] = React.useState<Platform>("facebook");
  const [url, setURL] = React.useState("");
  const [title, setTitle] = React.useState("");
  const [showAs, setShowAs] = React.useState<LiveStream["show_as"]>("player");
  const [preview, setPreview] = React.useState<string | null>(null);
  /** The result of the last action, and the stream it is about: once that changes, it says nothing any more. */
  const [result, setResult] = React.useState<{ about: string | null; notice: NoticeValue }>({ about: null, notice: null });
  const [fields, setFields] = React.useState<Record<string, string>>({});
  const action = useAction();
  const heading = React.useRef<HTMLHeadingElement>(null);

  const notice = result.about === (on?.id ?? null) ? result.notice : null;
  const say = (next: NoticeValue, about: string | null = null) => setResult({ about, notice: next });
  const facebook = platform === "facebook";
  const input: ManualInput = { platform, url, title, ...(facebook ? { show_as: showAs } : {}) };
  /** What was shown or refused belongs to what was typed then. */
  const changed = () => {
    setPreview(null);
    say(null);
    setFields({});
  };
  const refused = (error: unknown, about: string | null = null) => {
    const messages = fieldMessages(error);
    if (fieldCode(error, "show_as") !== undefined) messages.show_as = copy.noPlayer;
    if (fieldCode(error, "url") === "WRONG_PLATFORM") messages.url = copy.wrongPlatform[platform];
    setFields(messages);
    if (Object.keys(messages).length === 0) say({ error }, about);
  };

  const tryIt = () =>
    void action.run(async () => {
      changed();
      try {
        setPreview((await liveApi.preview(input)).embed_url);
      } catch (error) {
        refused(error);
      }
    });

  const start = () =>
    void action.run(async () => {
      say(null);
      setFields({});
      try {
        onStarted(await liveApi.start(input));
        setPreview(null);
        setURL("");
        setTitle("");
        // The button that was pressed is gone.
        heading.current?.focus();
      } catch (error) {
        const current = error instanceof ProblemError ? error.problem.current : undefined;
        if (current) onStarted(current);
        refused(error, current?.id);
      }
    });

  const stop = (id: string) =>
    void action.run(async () => {
      say(null);
      try {
        onStopped(await liveApi.stop(id));
        say({ ok: copy.stopped });
        heading.current?.focus();
      } catch (error) {
        say({ error }, id);
      }
    });

  return (
    <Panel ref={heading} title={copy.manual} testID="manual-live">
      {on ? (
        <>
          <div>
            <Notice value={notice} className="mb-3.5" />
            <OnNow stream={on} />
          </div>
          <Button
            type="button"
            variant="destructive"
            size="lg"
            disabled={action.busy}
            onClick={() => stop(on.id)}
            className="w-full border-destructive bg-card"
          >
            {action.busy ? copy.stopping : copy.stop}
          </Button>
        </>
      ) : (
        <form
          noValidate
          className="flex flex-col gap-3.5"
          onSubmit={(event) => {
            event.preventDefault();
            start();
          }}
        >
          <p className="-mt-2.5 text-[13px] text-muted-foreground">{copy.manualHint}</p>
          <PlatformChoice
            value={platform}
            onChange={(value) => {
              setPlatform(value);
              changed();
            }}
          />
          <Field compact label={copy.url} htmlFor="live-url" error={fields.url} announceError>
            <Input
              {...describe("live-url", fields.url)}
              type="url"
              inputMode="url"
              dir="ltr"
              autoComplete="off"
              placeholder="https://"
              value={url}
              onChange={(event) => {
                setURL(event.target.value);
                changed();
              }}
            />
          </Field>
          <Field compact optional label={copy.streamTitle} htmlFor="live-title" hint={copy.titleHint} error={fields.title} announceError>
            <Input
              {...describe("live-title", fields.title, copy.titleHint)}
              value={title}
              onChange={(event) => {
                setTitle(event.target.value);
                setFields({});
              }}
            />
          </Field>
          {facebook ? (
            <>
              <RadioSegmented
                id="live-show-as"
                label={copy.showAsLabel}
                options={waysToShow}
                value={showAs}
                onChange={(value) => {
                  setShowAs(value);
                  changed();
                }}
              >
                {fields.show_as ? (
                  <p role="alert" className="mt-1.5 text-sm font-medium text-destructive">
                    {fields.show_as}
                  </p>
                ) : (
                  <p className="mt-1.5 text-[13px] leading-[1.7] text-muted-foreground">{copy.showAsHint[showAs]}</p>
                )}
              </RadioSegmented>
              {showAs === "player" ? (
                <Button type="button" variant="secondary" size="sm" disabled={action.busy || url.trim() === ""} onClick={tryIt}>
                  {copy.preview}
                </Button>
              ) : null}
              {preview === null ? null : (
                <div data-testid="live-preview" className="aspect-video overflow-hidden rounded-lg border border-border bg-sh-navy-950">
                  <FacebookFrame url={preview} title={copy.previewTitle} />
                </div>
              )}
            </>
          ) : null}
          <div>
            <Notice value={notice} className="mb-3.5" />
            <Button type="submit" size="lg" disabled={action.busy} className="w-full bg-sh-live text-white hover:bg-sh-live/90">
              {copy.start}
            </Button>
          </div>
        </form>
      )}
    </Panel>
  );
}

/** The four platforms as the artboard draws them: buttons side by side, of which one is chosen. */
function PlatformChoice({ value, onChange }: { value: Platform; onChange: (platform: Platform) => void }) {
  return (
    <fieldset>
      <legend className="sr-only">{copy.platform}</legend>
      <div className="grid grid-cols-4 gap-2">
        {platforms.map((platform) => (
          <label
            key={platform}
            className={cn(
              "relative flex h-10 cursor-pointer items-center justify-center rounded-md border border-input bg-card text-small font-medium text-foreground",
              "has-[:checked]:border-primary has-[:checked]:bg-primary has-[:checked]:text-primary-foreground",
              "has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring has-[:focus-visible]:ring-offset-2 has-[:focus-visible]:ring-offset-card",
            )}
          >
            <input
              type="radio"
              name="live-platform"
              value={platform}
              checked={value === platform}
              onChange={() => onChange(platform)}
              // 40px as drawn, 44px to the finger.
              className="absolute -inset-y-0.5 inset-x-0 h-11 w-full cursor-[inherit] opacity-0"
            />
            {copy.platforms[platform]}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

function OnNow({ stream }: { stream: ManualStream }) {
  const { sheikhShortName } = useSite();
  const now = useNow(30_000);
  const shown = `${strings.public.live.badge(sheikhShortName)} ${strings.public.live.platforms[stream.platform].on}`.trim();
  return (
    <div className="flex flex-col gap-1.5">
      <p role="status" data-testid="manual-on" className="rounded-md bg-badge-youtube px-3 py-2.5 text-small leading-[1.7] text-badge-youtube-foreground">
        {copy.onNow(shown, clockInCairo(new Date(stream.ends_at)))}
      </p>
      {stream.title === null ? null : <p className="break-words text-small font-semibold">{stream.title}</p>}
      <div className="flex flex-wrap items-center justify-between gap-x-3">
        <p className="text-[13px] text-muted-foreground">
          {copy.startedBy(stream.started_by)}
          {now === null ? null : ` · ${since(new Date(stream.started_at), now)}`}
        </p>
        <a href={stream.url} target="_blank" rel="noopener noreferrer" className={cn(textButtonClass, "gap-1.5 px-0")}>
          {copy.open}
          <ExternalLink aria-hidden className="size-4" />
        </a>
      </div>
    </div>
  );
}
