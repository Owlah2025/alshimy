"use client";

import * as React from "react";
import {
  clampPosition,
  initialPlayer,
  isRunning,
  nextSpeed,
  reducePlayer,
  SKIP_SECONDS,
  type PlayerEvent,
  type PlayerState,
  type Track,
} from "@/lib/player/machine";

export type AudioPlayer<T extends Track = Track> = {
  state: PlayerState<T>;
  load: (track: T, position?: number) => void;
  /** Plays or pauses. It must run inside the press itself: a phone refuses to start a sound later. */
  toggle: () => void;
  pause: () => void;
  seek: (position: number) => void;
  skip: (direction: 1 | -1) => void;
  changeSpeed: () => void;
  /** After an error: the source is asked for again, and the sound goes on from the same place. */
  retry: () => void;
  /** Spread over the one `<audio>` element. */
  element: React.ComponentPropsWithRef<"audio">;
};

/**
 * One `<audio>` element and what is known about it (spec 003, research R8). The element is told what to
 * do here and nowhere else, and everything it reports goes through `reducePlayer`.
 */
export function useAudio<T extends Track>(): AudioPlayer<T> {
  const ref = React.useRef<HTMLAudioElement>(null);
  const [state, setState] = React.useState<PlayerState<T>>(initialPlayer);
  // The state as it is now, for a press that comes before the next render.
  const current = React.useRef(state);

  // Made once: what they need of the state they read from `current`.
  const actions = React.useMemo<Omit<AudioPlayer<T>, "state">>(() => {
    const send = (event: PlayerEvent<T>) => {
      current.current = reducePlayer(current.current, event);
      setState(current.current);
    };
    const start = () => {
      // Only a refusal of the browser is news here: a source that cannot be played and a pause that came
      // first are both reported by the element itself.
      ref.current?.play().catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "NotAllowedError") send({ type: "paused" });
      });
    };
    const seek = (position: number) => {
      const place = clampPosition(position, current.current.duration);
      if (ref.current) ref.current.currentTime = place;
      send({ type: "seek", position: place });
    };

    return {
      load(track, position = 0) {
        const before = current.current;
        send({ type: "load", track, position });
        if (current.current === before || !ref.current) return;
        ref.current.src = track.url;
        ref.current.currentTime = current.current.position;
      },
      toggle() {
        if (isRunning(current.current)) {
          ref.current?.pause();
          send({ type: "paused" });
          return;
        }
        if (current.current.status === "ended" && ref.current) ref.current.currentTime = 0;
        send({ type: "play" });
        start();
      },
      pause() {
        ref.current?.pause();
        send({ type: "paused" });
      },
      seek,
      skip: (direction) => seek(current.current.position + direction * SKIP_SECONDS),
      changeSpeed() {
        const speed = nextSpeed(current.current.speed);
        if (ref.current) {
          ref.current.defaultPlaybackRate = speed;
          ref.current.playbackRate = speed;
        }
        send({ type: "speed", speed });
      },
      retry() {
        if (!ref.current) return;
        send({ type: "retry" });
        ref.current.load();
        ref.current.currentTime = current.current.position;
        start();
      },
      element: {
        ref,
        preload: "metadata",
        onPlaying: () => send({ type: "playing" }),
        onWaiting: () => send({ type: "waiting" }),
        onPause: () => send({ type: "paused" }),
        onTimeUpdate: (event) => send({ type: "time", position: event.currentTarget.currentTime }),
        onDurationChange: (event) => send({ type: "duration", duration: event.currentTarget.duration }),
        onEnded: () => send({ type: "ended" }),
        onError: () => send({ type: "failed" }),
      },
    };
  }, []);

  return { state, ...actions };
}
