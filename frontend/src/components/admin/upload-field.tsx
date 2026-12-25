"use client";

import * as React from "react";
import { adminMessage } from "@/lib/admin/messages";
import type { StoredFile } from "@/lib/api/content";
import { formatBytes, formatDuration } from "@/lib/formatters/size";
import { strings } from "@/lib/strings";
import { acceptOf, type AttachedKind } from "@/lib/upload/upload";
import type { UploadState } from "@/lib/upload/use-upload";
import { useUpload } from "@/lib/upload/use-upload";
import { cn } from "@/lib/utils";
import { FileName } from "./file-name";
import { textButtonClass } from "./panel";

const copy = strings.content.upload;

/** A thin progress bar (AdminContent artboard, the R2 box). */
export function ProgressBar({ fraction, label }: { fraction: number; label: string }) {
  const percent = Math.floor(fraction * 100);
  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={percent}
      className="h-1.5 w-full overflow-hidden rounded-pill bg-border"
    >
      <div className="h-full rounded-pill bg-primary" style={{ inlineSize: `${percent}%` }} />
    </div>
  );
}

/** What an upload is doing, in the dashed box of the AdminContent artboard. */
export function UploadStatus({
  state,
  onRetry,
  onCancel,
}: {
  state: Exclude<UploadState, { phase: "idle" }>;
  onRetry: () => void;
  onCancel: () => void;
}) {
  return (
    <div className="rounded-[10px] border border-dashed border-input bg-background p-3.5" data-testid="upload-status" data-phase={state.phase}>
      <div className="flex justify-between gap-2 text-small">
        <span className="min-w-0 font-semibold">
          <FileName name={state.name} />
        </span>
        <span className="shrink-0 text-muted-foreground">{formatBytes(state.size)}</span>
      </div>
      {state.phase === "uploading" ? (
        <div className="mt-2.5">
          <ProgressBar fraction={state.fraction} label={copy.progressAria(state.name)} />
          <p className="mt-2 text-[13px] text-nav-muted">{copy.progress(Math.floor(state.fraction * 100))}</p>
        </div>
      ) : null}
      {state.phase === "processing" ? (
        <p role="status" className="mt-2 text-[13px] text-nav-muted">
          {copy.processing}
        </p>
      ) : null}
      {state.phase === "ready" ? (
        <p role="status" className="mt-2 text-[13px] text-badge-completed-foreground">
          {copy.ready}
          {state.file.durationSec !== null ? ` · ${formatDuration(state.file.durationSec)}` : null}
        </p>
      ) : null}
      {state.phase === "failed" ? (
        <p role="alert" className="mt-2 text-[13px] text-destructive">
          {adminMessage(state.error)}
        </p>
      ) : null}
      <div className="-mb-2 flex gap-3">
        {state.phase === "failed" && state.canContinue ? (
          <button type="button" onClick={onRetry} className={textButtonClass}>
            {copy.continue}
          </button>
        ) : null}
        <button type="button" onClick={onCancel} className={cn(textButtonClass, "text-destructive")}>
          {state.phase === "ready" ? strings.content.remove : copy.cancel}
        </button>
      </div>
    </div>
  );
}

/** What a field has while nobody has put a file there by hand: the sound that is made from our film (D16). */
export type AutomaticFile = {
  text: string;
  /** Null while there is nothing to hear yet. */
  url: string | null;
};

/**
 * One file of a record: the audio of a lesson, the cover or matn of a series, a new attachment.
 *
 * It shows the saved file with «استبدال», and an upload while it runs. The upload changes nothing by
 * itself: a ready file is handed to the form through `onChange`, and saving the form attaches it.
 * `onChange(undefined)` means unchanged and `onChange(null)` means the saved file is removed.
 */
export function UploadField({
  id,
  label,
  hint,
  kind,
  current,
  value,
  onChange,
  onBusy,
  error,
  chooseLabel = copy.choose,
  removable = true,
  automatic = null,
}: {
  id: string;
  label: string;
  hint?: string;
  kind: AttachedKind;
  current: StoredFile | null;
  value: string | null | undefined;
  onChange: (assetID: string | null | undefined, filename?: string) => void;
  onBusy?: (busy: boolean) => void;
  error?: string;
  chooseLabel?: string;
  removable?: boolean;
  automatic?: AutomaticFile | null;
}) {
  const input = React.useRef<HTMLInputElement>(null);
  const upload = useUpload(kind, (file, name) => onChange(file.assetID, name));
  const { state, busy, reset } = upload;

  const reportBusy = React.useRef(onBusy);
  React.useEffect(() => {
    reportBusy.current = onBusy;
  });
  React.useEffect(() => {
    reportBusy.current?.(busy);
    return () => reportBusy.current?.(false);
  }, [busy]);

  // The form was saved or reset: what was uploaded is now the saved file, or was let go.
  React.useEffect(() => {
    if (value === undefined && state.phase === "ready") reset();
  }, [value, state.phase, reset]);

  const labelID = `${id}-label`;
  const shown = value === null ? null : current;
  const name = shown?.filename ?? strings.content.none;
  const pick = () => input.current?.click();

  return (
    <div role="group" aria-labelledby={labelID} className="flex flex-col gap-1.5" data-testid={id}>
      <span id={labelID} className="text-[13px] font-semibold text-nav-muted">
        {label}
      </span>
      <input
        ref={input}
        type="file"
        accept={acceptOf(kind)}
        aria-label={label}
        className="sr-only"
        tabIndex={-1}
        onChange={(event) => {
          const file = event.target.files?.[0];
          event.target.value = "";
          if (!file) return;
          onChange(undefined);
          upload.start(file);
        }}
      />
      {state.phase !== "idle" ? (
        <UploadStatus
          state={state}
          onRetry={() => void upload.retry()}
          onCancel={() => {
            reset();
            onChange(undefined);
          }}
        />
      ) : shown ? (
        <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 text-[13px]">
          <span className="min-w-0 py-2.5">
            {shown.url ? (
              <a
                href={shown.url}
                target="_blank"
                rel="noreferrer"
                aria-label={copy.open(name)}
                className="[overflow-wrap:anywhere] hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <FileName name={name} />
              </a>
            ) : (
              <FileName name={name} />
            )}
            <span className="text-muted-foreground">
              {" · "}
              {shown.duration_sec !== null ? formatDuration(shown.duration_sec) : formatBytes(shown.size_bytes)}
            </span>
          </span>
          <span className="flex shrink-0">
            <button type="button" onClick={pick} className={textButtonClass}>
              {copy.replace}
            </button>
            {removable ? (
              <button type="button" onClick={() => onChange(null)} className={cn(textButtonClass, "text-destructive")}>
                {strings.content.remove}
              </button>
            ) : null}
          </span>
        </div>
      ) : automatic ? (
        <Automatic file={automatic} isBack={current !== null} onReplace={pick} />
      ) : (
        <button
          type="button"
          onClick={pick}
          className="min-h-11 rounded-md border border-dashed border-input bg-card px-3 text-[13px] text-primary hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {chooseLabel}
        </button>
      )}
      {error ? (
        <p role="alert" className="text-[13px] font-medium text-destructive">
          {error}
        </p>
      ) : hint && state.phase === "idle" ? (
        <p className="text-[13px] text-muted-foreground">{hint}</p>
      ) : null}
    </div>
  );
}

/** The browser's own player comes with «اسمعه», and nothing is loaded before. */
function Automatic({ file, isBack, onReplace }: { file: AutomaticFile; isBack: boolean; onReplace: () => void }) {
  const [heard, setHeard] = React.useState<string | null>(null);
  const player = React.useRef<HTMLAudioElement>(null);
  const listening = file.url !== null && heard === file.url;
  React.useEffect(() => {
    if (listening) player.current?.focus({ preventScroll: true });
  }, [listening]);
  return (
    <>
      <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 text-[13px]" data-testid="automatic-sound">
        <span className="min-w-0 py-2.5">{file.text}</span>
        <span className="flex shrink-0">
          {file.url && !listening ? (
            <button type="button" onClick={() => setHeard(file.url)} className={textButtonClass}>
              {strings.content.ownVideo.sound.listen}
            </button>
          ) : null}
          <button type="button" onClick={onReplace} className={textButtonClass}>
            {file.url ? copy.replace : copy.choose}
          </button>
        </span>
      </div>
      {listening ? <audio ref={player} controls autoPlay src={file.url ?? undefined} aria-label={file.text} className="w-full" /> : null}
      {isBack && file.url ? (
        <p role="status" className="text-[13px] text-nav-muted">
          {strings.content.ownVideo.sound.isBack}
        </p>
      ) : null}
    </>
  );
}
