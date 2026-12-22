"use client";

import * as React from "react";
import { Input } from "@/components/ui/input";
import type { VideoSource } from "@/lib/api/content";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { describe } from "./panel";

const copy = strings.content.lesson;

const options: { value: VideoSource; label: string; disabled?: boolean }[] = [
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
  return (
    <>
      <fieldset className="flex flex-col gap-1.5" aria-describedby={`${id}-r2`}>
        <legend className="mb-1.5 text-[13px] font-semibold text-nav-muted">{copy.source}</legend>
        <div className="grid grid-cols-3 rounded-[10px] bg-secondary p-1">
          {options.map((option) => (
            <label
              key={option.value}
              className={cn(
                "relative flex h-9 items-center justify-center rounded-md text-[13px] font-semibold text-nav-muted",
                "has-[:checked]:bg-card has-[:checked]:text-heading has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring",
                option.disabled ? "cursor-not-allowed" : "cursor-pointer",
              )}
            >
              <input
                type="radio"
                name={id}
                value={option.value}
                checked={source === option.value}
                disabled={option.disabled}
                onChange={() => onSource(option.value)}
                // 36px as drawn: the clear radio over it also covers the track's padding, 44px in all.
                className="absolute -inset-y-1 inset-x-0 h-11 w-full cursor-[inherit] opacity-0"
              />
              <span className={option.disabled ? "opacity-70" : undefined}>{option.label}</span>
            </label>
          ))}
        </div>
        <p id={`${id}-r2`} className="text-xs text-muted-foreground">
          {copy.r2}: {copy.r2Later}
        </p>
      </fieldset>
      {source === "youtube" ? (
        <div className="flex flex-col gap-1.5">
          <label htmlFor={urlID} className="text-[13px] font-semibold text-nav-muted">
            {copy.youtubeURL}
          </label>
          <Input
            {...describe(urlID, error, copy.youtubeNote)}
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
            <p id={`${urlID}-hint`} className="text-[13px] text-badge-completed-foreground">
              {copy.youtubeNote}
            </p>
          )}
        </div>
      ) : (
        <p className="rounded-[10px] bg-background p-3 text-[13px] text-nav-muted">{audioOnlyNote}</p>
      )}
    </>
  );
}
