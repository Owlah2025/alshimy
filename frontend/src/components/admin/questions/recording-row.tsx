"use client";

import * as React from "react";
import { PauseIcon, PlayIcon } from "@/components/player/icons";
import { useMedia } from "@/components/player/use-media";
import { formatDuration } from "@/lib/formatters/size";
import { isRunning, type Track } from "@/lib/player/machine";
import { wholeFile } from "@/lib/player/whole-file";
import { strings } from "@/lib/strings";

const words = strings.desk.recorder;

/** The recording of an answer in the panel (Admin artboard). Nothing is loaded before the first press. */
export function RecordingRow({
  duration,
  fetchFile,
  children,
}: {
  /** Null while nobody has measured it. */
  duration: number | null;
  fetchFile: (signal: AbortSignal) => Promise<Blob>;
  children?: React.ReactNode;
}) {
  const latest = React.useRef(fetchFile);
  React.useEffect(() => {
    latest.current = fetchFile;
  });
  const [source] = React.useState(() => wholeFile((signal) => latest.current(signal)));
  const { state, load, play, pause, unload, element } = useMedia<Track, HTMLAudioElement>(source);
  React.useEffect(() => unload, [unload]);

  const running = isRunning(state);
  const length = duration === null ? null : formatDuration(duration);
  const at = state.position > 0 && state.status !== "ended" ? formatDuration(state.position) : null;
  return (
    <div role="group" aria-label={words.aria} data-testid="recording" className="flex flex-col gap-1 rounded-md bg-background px-1.5 py-1">
      <div className="flex flex-wrap items-center gap-x-1">
        <button
          type="button"
          data-focus
          aria-label={running ? words.pause : words.play}
          aria-busy={state.status === "loading"}
          onClick={() => {
            if (running) return pause();
            load({ id: "answer", url: "", duration });
            play();
          }}
          className="flex size-11 shrink-0 items-center justify-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <span className="flex size-8 items-center justify-center rounded-full bg-primary text-primary-foreground">
            {running ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
          </span>
        </button>
        <span className="min-w-0 flex-1 text-[13px]" data-testid="recording-length">
          {length === null ? words.chosen : at === null ? strings.desk.voice(length) : words.playing(at, length)}
        </span>
        {children}
      </div>
      <div role="alert">
        {state.status === "error" ? <p className="px-2 pb-1 text-[13px] text-destructive">{words.cannotPlay}</p> : null}
      </div>
      <audio {...element} />
    </div>
  );
}
