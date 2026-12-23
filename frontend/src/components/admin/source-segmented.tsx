"use client";

import * as React from "react";
import { Input } from "@/components/ui/input";
import type { VideoSource } from "@/lib/api/content";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { describe } from "./panel";
import { RadioSegmented, type RadioOption } from "./radio-segmented";
import { useLinkCheck } from "./use-link-check";

const copy = strings.content.lesson;

const options: RadioOption<VideoSource>[] = [
  { value: "youtube", label: copy.youtube },
  // Shown so the choice is known, and off until spec 005 (US2, scenario 3).
  { value: "r2", label: copy.r2, disabled: true },
  { value: "none", label: copy.noVideo },
];

/** «مصدر الفيديو» (AdminContent artboard): the three sources and what the chosen one needs. */
export function SourceSegmented({
  id,
  source,
  onSource,
  url,
  onURL,
  error,
  audioOnlyNote,
}: {
  id: string;
  source: VideoSource;
  onSource: (source: VideoSource) => void;
  url: string;
  onURL: (url: string) => void;
  error?: string;
  audioOnlyNote: string;
}) {
  const urlID = `${id}-url`;
  const check = useLinkCheck(source === "youtube" ? url : "");
  const note = !check ? copy.youtubeNote : check.reason ? copy.notPlayable[check.reason] : copy.playable;
  return (
    <>
      <RadioSegmented id={id} label={copy.source} options={options} value={source} onChange={onSource} describedBy={`${id}-r2`}>
        <p id={`${id}-r2`} className="text-xs text-muted-foreground">
          {copy.r2}: {copy.r2Later}
        </p>
      </RadioSegmented>
      {source === "youtube" ? (
        <div className="flex flex-col gap-1.5">
          <label htmlFor={urlID} className="text-[13px] font-semibold text-nav-muted">
            {copy.youtubeURL}
          </label>
          <Input
            {...describe(urlID, error, note)}
            type="url"
            inputMode="url"
            dir="ltr"
            controlSize="sm"
            placeholder="https://youtu.be/…"
            value={url}
            onChange={(event) => onURL(event.target.value)}
          />
          {error ? (
            <p id={`${urlID}-error`} className="text-[13px] font-medium text-destructive">
              {error}
            </p>
          ) : (
            <p
              id={`${urlID}-hint`}
              aria-live="polite"
              data-testid="link-check"
              className={cn("text-[13px]", check?.reason ? "font-medium text-badge-ongoing-foreground" : "text-badge-completed-foreground")}
            >
              {note}
            </p>
          )}
        </div>
      ) : (
        <p className="rounded-[10px] bg-background p-3 text-[13px] text-nav-muted">{audioOnlyNote}</p>
      )}
    </>
  );
}
