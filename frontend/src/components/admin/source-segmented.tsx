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
  { value: "r2", label: copy.ownVideo },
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
  ownVideo,
  ownOnItsWay,
}: {
  id: string;
  /** The source that is open. «فيديو مرفوع» can be open while the lesson still shows another one. */
  source: VideoSource;
  onSource: (source: VideoSource) => void;
  url: string;
  onURL: (url: string) => void;
  error?: string;
  audioOnlyNote: string;
  /** The box of our own film. */
  ownVideo: React.ReactNode;
  /** A film will take the place of whatever is chosen here. */
  ownOnItsWay: boolean;
}) {
  const urlID = `${id}-url`;
  const check = useLinkCheck(source === "youtube" ? url : "");
  const note = !check ? copy.youtubeNote : check.reason ? copy.notPlayable[check.reason] : copy.playable;
  return (
    <>
      <RadioSegmented id={id} label={copy.source} options={options} value={source} onChange={onSource} />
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
      ) : source === "r2" ? (
        ownVideo
      ) : (
        <p className="rounded-[10px] bg-background p-3 text-[13px] text-nav-muted">{audioOnlyNote}</p>
      )}
      {source !== "r2" && ownOnItsWay ? (
        <p className="text-[13px] font-medium text-badge-ongoing-foreground" data-testid="own-video-on-its-way">
          {strings.content.ownVideo.onItsWay}
        </p>
      ) : null}
    </>
  );
}
