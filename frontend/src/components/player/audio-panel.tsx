"use client";

import * as React from "react";
import { isRunning, nextSpeed } from "@/lib/player/machine";
import { formatDuration } from "@/lib/formatters/size";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { PauseIcon, PlayIcon, SkipIcon } from "./icons";
import { SeekBar } from "./seek-bar";
import { SpeedButton } from "./speed-button";
import type { AudioPlayer } from "./use-audio";

type Offer = { title: string; onPlay: () => void };

const words = strings.public.player;

const roundButton =
  "flex shrink-0 items-center justify-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";
const skipButton = cn(roundButton, "size-12 lg:size-[52px] [&_svg]:size-[26px] lg:[&_svg]:size-7");
const textButton =
  "min-h-11 rounded-md px-2 font-semibold text-sh-gold-300 underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";

const never = () => () => {};
/** False in the HTML the server sent, true once the page is alive. */
function useHydrated(): boolean {
  return React.useSyncExternalStore(never, () => true, () => false);
}

/**
 * The large audio player of a lesson (Lesson and LessonDesktop artboards). Until the page is alive, and
 * without JavaScript, the browser's own control is in its place, in a box of the same height (FR-033).
 *
 * A lesson that this device left in the middle says from where it goes on, with a way back to its start
 * (D5). At the end of a lesson the next one is offered, and does not start by itself (FR-024).
 */
export function AudioPanel({ audio, url, next, className }: { audio: Omit<AudioPlayer, "load">; url: string; next: Offer | null; className?: string }) {
  const playButton = React.useRef<HTMLButtonElement>(null);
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
            {state.resumeFrom === null ? null : (
              <p className="-mb-1 mt-1 flex flex-wrap items-center justify-center gap-x-3 text-sm text-on-navy-muted" data-testid="resume">
                {words.resume(formatDuration(state.resumeFrom))}
                <button
                  type="button"
                  onClick={() => {
                    audio.seek(0);
                    // The line goes away with the press, so the focus moves to where the next one is.
                    playButton.current?.focus();
                  }}
                  className={textButton}
                >
                  {words.fromStart}
                </button>
              </p>
            )}
            <div className="mt-2.5 flex flex-wrap items-center justify-center gap-x-5 gap-y-2 lg:mt-3.5 lg:gap-x-7">
              <button type="button" aria-label={words.back} onClick={() => audio.skip(-1)} className={skipButton}>
                <SkipIcon way="back" />
              </button>
              <button
                ref={playButton}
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
                <SkipIcon way="forward" />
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
              className={textButton}
            >
              {words.retry}
            </button>
          </p>
        ) : null}
      </div>
      <div role="status">
        {next ? (
          <div className="mt-4 flex items-center gap-3 border-t border-on-navy-border pt-4" data-testid="next-lesson">
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="text-xs text-on-navy-muted">{words.next}</span>
              <span className="text-[15px] font-semibold">{next.title}</span>
            </span>
            <button
              type="button"
              aria-label={words.playNext}
              onClick={next.onPlay}
              className={cn(roundButton, "size-11 bg-sh-gold-500 text-sh-navy-900")}
            >
              <PlayIcon size={18} />
            </button>
          </div>
        ) : null}
      </div>
    </div>
  );
}
