"use client";

import * as React from "react";
import { PauseIcon, PlayIcon } from "@/components/player/icons";
import { usePlayer, type Guest } from "@/components/player/player-provider";
import { SeekBar } from "@/components/player/seek-bar";
import { useHydrated } from "@/components/player/use-hydrated";
import { soundFile, useMedia } from "@/components/player/use-media";
import { Button } from "@/components/ui/button";
import { formatDuration } from "@/lib/formatters/size";
import { isRunning, type Track } from "@/lib/player/machine";
import { wholeFile } from "@/lib/player/whole-file";
import { strings } from "@/lib/strings";

const words = strings.public.player;
const { recording } = strings.public.track;

/** Where a recording is: a published one has an address, and a private one is fetched whole. */
export type Recording = string | ((signal: AbortSignal) => Promise<Blob>);

/**
 * The recording of an answer: play or pause, a line that can be moved, both times (`contracts/ui-routes.md`). It is no
 * lesson, so it is not remembered and does not go on to the next page, but one thing plays at a time: it takes the turn
 * from a lesson, and a lesson takes it back. Nothing is loaded before the first press. `file` stays the same. Without
 * JavaScript a published recording has the browser's own control.
 */
export function AnswerPlayer({ duration, file }: { duration: number; file: Recording }) {
  const { lend, takeBack } = usePlayer();
  const hydrated = useHydrated();
  const source = React.useMemo(() => (typeof file === "string" ? soundFile : wholeFile(file)), [file]);
  const { state, load, play, pause, skip, seek, retry, unload, element } = useMedia<Track, HTMLAudioElement>(source);

  const guest = React.useMemo<Guest>(() => {
    const track: Track = { id: "answer", url: typeof file === "string" ? file : "", duration };
    const made: Guest = {
      title: recording,
      pause,
      skip,
      seek(position) {
        load(track);
        seek(position);
      },
      play() {
        lend(made);
        load(track);
        play();
      },
    };
    return made;
  }, [duration, file, lend, load, play, pause, skip, seek]);
  React.useEffect(
    () => () => {
      takeBack(guest);
      unload();
    },
    [guest, takeBack, unload],
  );

  const running = isRunning(state);
  const length = state.duration ?? duration;
  if (!hydrated && typeof file === "string") {
    return <audio controls preload="none" src={file} aria-label={recording} className="h-[54px] w-full" />;
  }
  return (
    <div role="group" aria-label={recording} data-testid="answer-player" className="min-h-[54px]">
      <div className="flex items-center gap-3">
        <button
          type="button"
          aria-label={running ? words.pause : words.play}
          aria-busy={state.status === "loading"}
          onClick={running ? pause : guest.play}
          className="relative flex size-12 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-card"
        >
          {running ? <PauseIcon size={20} /> : <PlayIcon size={20} />}
          {state.status === "loading" ? (
            <span aria-hidden className="absolute -inset-1 animate-spin rounded-full border-2 border-input border-t-primary motion-reduce:animate-none" />
          ) : null}
        </button>
        <div className="min-w-0 flex-1 pt-3.5">
          <SeekBar position={state.position} duration={length} onSeek={guest.seek} className="seek-bar-card" />
          <div className="mt-1.5 flex justify-between text-xs text-muted-foreground">
            <span data-testid="answer-position">{formatDuration(state.position)}</span>
            <span>{formatDuration(length)}</span>
          </div>
        </div>
      </div>
      <div role="alert">
        {state.status === "error" ? (
          <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-destructive">
            {words.error}
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                lend(guest);
                retry();
              }}
            >
              {words.retry}
            </Button>
          </div>
        ) : null}
      </div>
      <audio {...element} />
    </div>
  );
}
