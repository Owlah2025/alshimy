"use client";

import * as React from "react";
import { RotateCcw, RotateCw } from "lucide-react";
import { isRunning, nextSpeed } from "@/lib/player/machine";
import { formatDuration } from "@/lib/formatters/size";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { PauseIcon, PlayIcon } from "./icons";
import { SeekBar } from "./seek-bar";
import { SpeedButton } from "./speed-button";
import type { AudioPlayer } from "./use-audio";

const words = strings.public.player;

const roundButton =
  "flex shrink-0 items-center justify-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";
const skipButton = cn(roundButton, "size-12 lg:size-[52px] [&_svg]:size-[26px] lg:[&_svg]:size-7");

const never = () => () => {};
/** False in the HTML the server sent, true once the page is alive. */
function useHydrated(): boolean {
  return React.useSyncExternalStore(never, () => true, () => false);
}

/**
 * The large audio player of a lesson (Lesson and LessonDesktop artboards). Until the page is alive, and
 * without JavaScript, the browser's own control is in its place, in a box of the same height (FR-033).
 */
export function AudioPanel({ audio, url, className }: { audio: Omit<AudioPlayer, "load">; url: string; className?: string }) {
  const { state } = audio;
  const running = isRunning(state);
  const hydrated = useHydrated();

  return (
    <div
      className={cn("bg-pattern rounded-lg px-4 py-5 text-sh-ivory lg:rounded-[16px] lg:px-10 lg:py-9", className)}
      data-testid="audio-panel"
    >
      <div className="flex min-h-[152px] flex-col justify-center lg:min-h-32">
        {hydrated ? (
          <>
            <SeekBar position={state.position} duration={state.duration} onSeek={audio.seek} />
            <div className="mt-2 flex justify-between text-xs text-on-navy-muted lg:mt-2.5 lg:text-caption">
              <span data-testid="audio-position">{formatDuration(state.position)}</span>
              <span>{state.duration === null ? null : formatDuration(state.duration)}</span>
            </div>
            <div className="mt-2.5 flex flex-wrap items-center justify-center gap-x-5 gap-y-2 lg:mt-3.5 lg:gap-x-7">
              <button type="button" aria-label={words.back} onClick={() => audio.skip(-1)} className={skipButton}>
                <RotateCcw strokeWidth={1.75} aria-hidden />
              </button>
              <button
                type="button"
                aria-label={running ? words.pause : words.play}
                aria-busy={state.status === "loading"}
                onClick={audio.toggle}
                className={cn(
                  roundButton,
                  "size-[68px] bg-sh-gold-500 text-sh-navy-900 lg:size-[76px] lg:[&_svg]:size-7",
                )}
              >
                {running ? <PauseIcon size={26} /> : <PlayIcon size={26} />}
              </button>
              <button type="button" aria-label={words.forward} onClick={() => audio.skip(1)} className={skipButton}>
                <RotateCw strokeWidth={1.75} aria-hidden />
              </button>
              <span className="flex basis-full justify-center lg:basis-auto">
                <SpeedButton speed={state.speed} onPress={() => audio.setSpeed(nextSpeed(state.speed))} />
              </span>
            </div>
          </>
        ) : (
          <audio controls preload="metadata" src={url} className="w-full" />
        )}
      </div>
      <div role="alert">
        {state.status === "error" ? (
          <p className="mt-3 flex flex-wrap items-center justify-center gap-x-3 text-sm">
            {words.error}
            <button
              type="button"
              onClick={audio.retry}
              className="h-11 rounded-md px-2 font-semibold text-sh-gold-300 underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300"
            >
              {words.retry}
            </button>
          </p>
        ) : null}
      </div>
    </div>
  );
}
