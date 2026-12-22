"use client";

import * as React from "react";
import { readPlayback } from "@/lib/api/playback";
import { listening, offeredPosition } from "@/lib/player/listening-store";
import { clampPosition, SKIP_SECONDS, type PlayerState, type Speed, type Track } from "@/lib/player/machine";
import { useAudio, type AudioPlayer } from "./use-audio";

/** A lesson, as the player and the device's lock screen show it. */
export type LessonTrack = Track & { title: string; subtitle: string; href: string; seriesID: string | null };

type Player = AudioPlayer<LessonTrack> & {
  /** Plays a lesson from a place, instead of the one before it. It must run inside the press itself. */
  start: (track: LessonTrack, position: number) => void;
};

const PlayerContext = React.createContext<Player | null>(null);

/** How often the place is written down while the sound plays. */
const KEEP_EVERY_SECONDS = 5;

function keep({ track, position, duration }: PlayerState<LessonTrack>): void {
  if (track) listening.keep(track, position, duration);
}

/**
 * The one `<audio>` of the public site (FR-018, FR-019; research R8). It stands in the public layout,
 * which stays while the visitor goes from page to page, and so does the sound. The place in the lesson is
 * kept on the device: every five seconds, at every pause, and when the page goes away.
 */
export function PlayerProvider({ children }: { children: React.ReactNode }) {
  const audio = useAudio<LessonTrack>();
  const { state, load, setSpeed } = audio;
  const latest = React.useRef(state);
  React.useEffect(() => {
    latest.current = state;
  });

  React.useEffect(() => setSpeed(listening.speed()), [setSpeed]);
  // What the last visit left in the player, paused at its place, if it is still public (FR-005).
  React.useEffect(() => {
    const id = listening.held();
    if (id === null) return;
    let left = false;
    void readPlayback(id).then((answer) => {
      if (left || answer === null) return;
      if (answer === "gone") listening.forget(id);
      else if (latest.current.track === null) load(answer, offeredPosition(listening.all()[id]) ?? 0);
    });
    return () => {
      left = true;
    };
  }, [load]);

  const step = Math.floor(state.position / KEEP_EVERY_SECONDS);
  React.useEffect(() => keep(latest.current), [step, state.status, state.track]);
  React.useEffect(() => {
    const leave = () => keep(latest.current);
    // A phone can end a page in the background without another word, so its going there counts too.
    const hide = () => document.visibilityState === "hidden" && leave();
    window.addEventListener("pagehide", leave);
    document.addEventListener("visibilitychange", hide);
    window.addEventListener("storage", listening.announce);
    return () => {
      leave();
      window.removeEventListener("pagehide", leave);
      document.removeEventListener("visibilitychange", hide);
      window.removeEventListener("storage", listening.announce);
    };
  }, []);

  const player: Player = {
    ...audio,
    setSpeed(speed: Speed) {
      setSpeed(speed);
      listening.keepSpeed(speed);
    },
    start(track, position) {
      keep(latest.current);
      audio.load(track, position);
      audio.toggle();
      listening.hold(track.id);
    },
  };

  return (
    <PlayerContext.Provider value={player}>
      {children}
      <audio {...audio.element} data-testid="audio" />
    </PlayerContext.Provider>
  );
}

export function usePlayer(): Player {
  const player = React.useContext(PlayerContext);
  if (!player) throw new Error("The player is used outside the public pages.");
  return player;
}

/**
 * The controls of one lesson, on its page. While the player holds another lesson, or none, they show this
 * one paused, and the first press of play takes the player over (Q15).
 */
export function useLessonAudio(track: LessonTrack): AudioPlayer<LessonTrack> {
  const player = usePlayer();
  const [place, setPlace] = React.useState(0);
  if (player.state.track?.id === track.id) return player;

  const seek = (position: number) => setPlace(clampPosition(position, track.duration));
  return {
    ...player,
    state: { track, status: "paused", position: place, duration: track.duration, speed: player.state.speed },
    toggle: () => player.start(track, place),
    pause: () => {},
    seek,
    skip: (direction) => seek(place + direction * SKIP_SECONDS),
  };
}
