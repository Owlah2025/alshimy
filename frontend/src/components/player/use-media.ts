"use client";

import * as React from "react";
import {
  clampPosition,
  initialPlayer,
  isRunning,
  reducePlayer,
  SKIP_SECONDS,
  type PlayerEvent,
  type PlayerState,
  type Speed,
  type Track,
} from "@/lib/player/machine";

export type MediaPlayer<T extends Track = Track, E extends HTMLMediaElement = HTMLMediaElement> = {
  state: PlayerState<T>;
  /** The state as it is now, for who asks between two renders. */
  now: () => PlayerState<T>;
  load: (track: T, position?: number) => void;
  /** Stops, and lets go of the lesson. */
  unload: () => void;
  /** It must run inside the press itself: a phone refuses to start a sound later. */
  play: () => void;
  toggle: () => void;
  pause: () => void;
  seek: (position: number) => void;
  skip: (direction: 1 | -1) => void;
  /** Another device went on since: a paused lesson moves there and offers it. */
  restore: (position: number) => void;
  setSpeed: (speed: Speed) => void;
  /** After an error: the source is asked for again, and the sound goes on from the same place. */
  retry: () => void;
  /** Spread over the one element. */
  element: MediaEvents<E> & { ref: React.RefCallback<E> };
};

type MediaEvents<E extends HTMLMediaElement> = Pick<
  React.DOMAttributes<E>,
  "onPlaying" | "onWaiting" | "onPause" | "onSeeking" | "onTimeUpdate" | "onDurationChange" | "onEnded" | "onError"
>;

/** How a lesson gets into the element. `position` is the place to go on from, whenever it is asked. */
export type MediaSource<T extends Track, E extends HTMLMediaElement> = {
  open: (element: E, track: T, position: () => number, onFailed: () => void) => void;
  /** Once more after a failure, at the same place. */
  again: (element: E, track: T, position: () => number, onFailed: () => void) => void;
  close: (element: E) => void;
};

/** A sound file is one address. */
export const soundFile: MediaSource<Track, HTMLAudioElement> = {
  open(element, track, position) {
    element.src = track.url;
    element.currentTime = position();
  },
  again(element, _track, position) {
    element.load();
    element.currentTime = position();
  },
  close(element) {
    element.removeAttribute("src");
    element.load();
  },
};

/**
 * One `<audio>` or `<video>` and what is known about it (spec 003, research R8). The element is told what to
 * do here and nowhere else, and everything it reports goes through `reducePlayer`. `source` stays the same object.
 */
export function useMedia<T extends Track, E extends HTMLMediaElement>(source: MediaSource<T, E>): MediaPlayer<T, E> {
  const ref = React.useRef<E | null>(null);
  const [state, setState] = React.useState<PlayerState<T>>(initialPlayer);
  // The state as it is now, for a press that comes before the next render.
  const current = React.useRef(state);
  /** Where the element was last sent. */
  const sentTo = React.useRef(0);

  // Made once: what they need of the state they read from `current`.
  const actions = React.useMemo<Omit<MediaPlayer<T, E>, "state">>(() => {
    const send = (event: PlayerEvent<T>) => {
      current.current = reducePlayer(current.current, event);
      setState(current.current);
    };
    const place = () => current.current.position;
    const failed = () => send({ type: "failed" });
    const start = () => {
      // Only a refusal of the browser is news here: a source that cannot be played and a pause that came
      // first are both reported by the element itself.
      ref.current?.play().catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "NotAllowedError") send({ type: "paused" });
      });
    };
    const seek = (position: number) => {
      const to = clampPosition(position, current.current.duration);
      if (ref.current) ref.current.currentTime = to;
      send({ type: "seek", position: to });
    };

    const retry = () => {
      const { track } = current.current;
      if (!ref.current || !track) return;
      send({ type: "retry" });
      source.again(ref.current, track, place, failed);
      start();
    };
    const play = () => {
      if (isRunning(current.current)) return;
      // An element that failed plays nothing until its source is asked for again.
      if (current.current.status === "error") return retry();
      if (current.current.status === "ended" && ref.current) ref.current.currentTime = 0;
      send({ type: "play" });
      start();
    };
    const pause = () => {
      ref.current?.pause();
      send({ type: "paused" });
    };

    return {
      now: () => current.current,
      load(track, position = 0) {
        const before = current.current;
        send({ type: "load", track, position });
        if (current.current !== before && ref.current) source.open(ref.current, track, place, failed);
      },
      unload() {
        send({ type: "unload" });
        ref.current?.pause();
        if (ref.current) source.close(ref.current);
      },
      play,
      toggle: () => (isRunning(current.current) ? pause() : play()),
      pause,
      seek,
      restore(position) {
        const { status, duration } = current.current;
        if (status !== "paused") return;
        if (ref.current) ref.current.currentTime = clampPosition(position, duration);
        send({ type: "restore", position });
      },
      skip: (direction) => seek(current.current.position + direction * SKIP_SECONDS),
      setSpeed(speed) {
        if (ref.current) {
          ref.current.defaultPlaybackRate = speed;
          ref.current.playbackRate = speed;
        }
        send({ type: "speed", speed });
      },
      retry,
      element: {
        // The last element stays known after it left the page: what is open in it still has to be closed.
        ref: (element) => {
          if (element) ref.current = element;
        },
        onPlaying: () => send({ type: "playing" }),
        onWaiting: () => send({ type: "waiting" }),
        onPause: () => send({ type: "paused" }),
        onSeeking: ({ currentTarget }) => {
          sentTo.current = currentTarget.currentTime;
        },
        // Two times 0 are no place of the visitor. An element that has just got another source stands there until it knows it.
        // And Chrome says it of a film that is paused while it goes to its first place, although it plays on from that place.
        onTimeUpdate: ({ currentTarget: { currentTime, paused, readyState } }) => {
          if (readyState === 0 || (paused && currentTime === 0 && sentTo.current > 0)) return;
          send({ type: "time", position: currentTime });
        },
        onDurationChange: (event) => send({ type: "duration", duration: event.currentTarget.duration }),
        onEnded: () => send({ type: "ended" }),
        onError: failed,
      },
    };
  }, [source]);

  return { state, ...actions };
}
