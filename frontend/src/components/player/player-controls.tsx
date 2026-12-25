"use client";

import * as React from "react";
import { formatDuration } from "@/lib/formatters/size";
import { isRunning, nextSpeed } from "@/lib/player/machine";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { PauseIcon, PlayIcon, SkipIcon } from "./icons";
import { SeekBar } from "./seek-bar";
import { SpeedButton } from "./speed-button";
import type { MediaPlayer } from "./use-media";

const words = strings.public.player;

export const roundButton =
  "flex shrink-0 items-center justify-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";
const skipButton = cn(roundButton, "size-12 lg:size-[52px] [&_svg]:size-[26px] lg:[&_svg]:size-7");
export const textButton =
  "min-h-11 rounded-md px-2 font-semibold text-sh-gold-300 underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";

/**
 * The controls of the large player (Lesson and LessonDesktop artboards), for the sound and, under its picture, for
 * our own film: the bar with both times, the place it goes on from (D5), 15 seconds back and forward, play and speed.
 * `children` stand beside the speed, in a row of their own.
 */
export function PlayerControls({
  player,
  resumeFrom,
  testID,
  waiting,
  takesFocus = false,
  children,
}: {
  player: Pick<MediaPlayer, "state" | "seek" | "skip" | "toggle" | "setSpeed">;
  resumeFrom: number | null;
  /** The name of the place for the tests, `audio` or `video`. */
  testID: string;
  /** What a screen reader hears while the ring turns; without it there is no ring. */
  waiting?: string;
  /** The button that was pressed is gone, so the next press is here. */
  takesFocus?: boolean;
  children?: React.ReactNode;
}) {
  const playButton = React.useRef<HTMLButtonElement>(null);
  const { state } = player;
  const running = isRunning(state);
  const ring = waiting !== undefined && state.status === "loading";
  React.useEffect(() => {
    if (takesFocus) playButton.current?.focus({ preventScroll: true });
  }, [takesFocus]);

  return (
    <>
      <SeekBar position={state.position} duration={state.duration} onSeek={player.seek} />
      <div className="mt-2 flex justify-between text-xs text-on-navy-muted lg:mt-2.5 lg:text-caption">
        <span data-testid={`${testID}-position`}>{formatDuration(state.position)}</span>
        <span>{state.duration === null ? null : formatDuration(state.duration)}</span>
      </div>
      {resumeFrom === null ? null : (
        <p className="-mb-1 mt-1 flex flex-wrap items-center justify-center gap-x-3 text-sm text-on-navy-muted" data-testid="resume">
          {words.resume(formatDuration(resumeFrom))}
          <button
            type="button"
            onClick={() => {
              player.seek(0);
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
        <button type="button" aria-label={words.back} onClick={() => player.skip(-1)} className={skipButton}>
          <SkipIcon way="back" />
        </button>
        <button
          ref={playButton}
          type="button"
          aria-label={running ? words.pause : words.play}
          aria-busy={state.status === "loading"}
          onClick={player.toggle}
          className={cn(roundButton, "size-[68px] bg-sh-gold-500 text-sh-navy-900 lg:size-[76px] lg:[&_svg]:size-7", ring && "relative")}
        >
          {running ? <PauseIcon size={26} /> : <PlayIcon size={26} />}
          {ring ? (
            <span
              aria-hidden
              className="absolute -inset-1.5 animate-spin rounded-full border-[3px] border-on-navy-border border-t-sh-gold-300 motion-reduce:animate-none"
            />
          ) : null}
        </button>
        <button type="button" aria-label={words.forward} onClick={() => player.skip(1)} className={skipButton}>
          <SkipIcon way="forward" />
        </button>
        <span className={cn("flex basis-full justify-center", children ? "flex-wrap gap-2" : "lg:basis-auto")}>
          <SpeedButton speed={state.speed} onPress={() => player.setSpeed(nextSpeed(state.speed))} />
          {children}
        </span>
      </div>
      {waiting === undefined ? null : (
        <p role="status" className="sr-only">
          {ring ? waiting : null}
        </p>
      )}
    </>
  );
}

/** «حاول تاني» after a failure, read out at once. */
export function PlayerFailure({ player, text }: { player: Pick<MediaPlayer, "state" | "retry">; text: string }) {
  return (
    <div role="alert">
      {player.state.status === "error" ? (
        <p className="mt-3 flex flex-wrap items-center justify-center gap-x-3 text-sm">
          {text}
          <button type="button" onClick={player.retry} className={textButton}>
            {words.retry}
          </button>
        </p>
      ) : null}
    </div>
  );
}

/** The next lesson, offered at the end of this one. It does not start by itself (FR-024). */
export function NextOffer({ next }: { next: { title: string; label: string; onPlay: () => void } | null }) {
  return (
    <div role="status">
      {next ? (
        <div className="mt-4 flex items-center gap-3 border-t border-on-navy-border pt-4" data-testid="next-lesson">
          <span className="flex min-w-0 flex-1 flex-col">
            <span className="text-xs text-on-navy-muted">{words.next}</span>
            <span className="text-[15px] font-semibold">{next.title}</span>
          </span>
          <button type="button" aria-label={next.label} onClick={next.onPlay} className={cn(roundButton, "size-11 bg-sh-gold-500 text-sh-navy-900")}>
            <PlayIcon size={18} />
          </button>
        </div>
      ) : null}
    </div>
  );
}
