"use client";

import * as React from "react";
import { useSite } from "@/components/site-provider";
import { readNextLesson, readPlayback } from "@/lib/api/playback";
import { listening, offeredPosition } from "@/lib/player/listening-store";
import { clampPosition, isRunning, SKIP_SECONDS, type PlayerState, type Speed, type Track } from "@/lib/player/machine";
import { listenToLockScreen, showLesson, showPlace } from "@/lib/player/media-session";
import { openTabsChannel, type TabsChannel } from "@/lib/player/tabs-channel";
import { useAudio, type AudioPlayer } from "./use-audio";
import { useListening } from "./use-listening";

/** A lesson, as the player and the device's lock screen show it. */
export type LessonTrack = Track & { title: string; subtitle: string; href: string; seriesID: string | null };

type Player = AudioPlayer<LessonTrack> & {
  /** Plays a lesson from a place, instead of the one before it. It must run inside the press itself. */
  start: (track: LessonTrack, position: number) => void;
  /** Lets go of the lesson; its place stays remembered. */
  close: () => void;
  /** After the end of a lesson, the one to offer; it never starts by itself (FR-024). */
  next: LessonTrack | null;
  startNext: () => void;
};

const PlayerContext = React.createContext<Player | null>(null);

/** How often the place is written down while the sound plays. */
const KEEP_EVERY_SECONDS = 5;

const remembered = (id: string) => offeredPosition(listening.all()[id]) ?? 0;

const lockScreen = () => navigator.mediaSession as MediaSession | undefined;

/**
 * Writes the place down, once for each place: a tab that only holds a lesson does not write over what
 * another tab heard since.
 */
function useKeeper() {
  const kept = React.useRef<{ id: string; position: number } | null>(null);
  return React.useCallback(({ track, position, duration, resumeFrom }: PlayerState<LessonTrack>) => {
    if (!track || resumeFrom !== null || (kept.current?.id === track.id && kept.current.position === position)) return;
    kept.current = { id: track.id, position };
    listening.keep(track, position, duration);
  }, []);
}

/** The lesson after one that has ended. */
function useNextLesson({ track, status }: PlayerState<LessonTrack>): LessonTrack | null {
  const [offer, setOffer] = React.useState<{ after: LessonTrack; next: LessonTrack | null } | null>(null);
  const ended = status === "ended" ? track : null;
  React.useEffect(() => {
    if (!ended) return;
    let left = false;
    void readNextLesson(ended).then((next) => {
      if (!left) setOffer({ after: ended, next });
    });
    return () => {
      left = true;
    };
  }, [ended]);
  return ended && offer?.after === ended ? offer.next : null;
}

/**
 * The one `<audio>` of the public site (FR-018, FR-019; research R8). It stands in the public layout,
 * which stays while the visitor goes from page to page, and so does the sound. The place in the lesson is
 * kept on the device: every five seconds, at every pause, and when the page goes away.
 */
export function PlayerProvider({ children }: { children: React.ReactNode }) {
  const { sheikhName } = useSite();
  const audio = useAudio<LessonTrack>();
  const { state, load, play, pause, seek, skip, setSpeed } = audio;
  const { track, status, duration, speed } = state;
  const running = isRunning(state);
  const next = useNextLesson(state);
  const keep = useKeeper();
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
      else if (latest.current.track === null) load(answer, remembered(id));
    });
    return () => {
      left = true;
    };
  }, [load]);
  // The next visit finds the lesson again, unless it was heard to its end.
  React.useEffect(() => {
    if (track) listening.hold(status === "ended" ? null : track.id);
  }, [track, status]);

  const step = Math.floor(state.position / KEEP_EVERY_SECONDS);
  React.useEffect(() => keep(latest.current), [keep, step, status, track]);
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
  }, [keep]);

  // One sound at a time over all the tabs (FR-018).
  const tabs = React.useRef<TabsChannel | null>(null);
  React.useEffect(() => {
    const channel = openTabsChannel(pause);
    tabs.current = channel;
    return () => channel.close();
  }, [pause]);
  React.useEffect(() => {
    if (running) tabs.current?.take();
  }, [running]);

  // The lock screen and the headset (FR-020).
  React.useEffect(() => listenToLockScreen(lockScreen(), { play, pause, skip, seek }), [play, pause, skip, seek]);
  React.useEffect(() => {
    showLesson(lockScreen(), track && { title: track.title, series: track.subtitle, sheikh: sheikhName });
  }, [track, sheikhName]);
  React.useEffect(() => {
    showPlace(lockScreen(), track && { running, position: latest.current.position, duration, speed });
  }, [track, running, duration, speed, step]);

  const start = (lesson: LessonTrack, position: number) => {
    keep(latest.current);
    load(lesson, position);
    play();
  };
  const player: Player = {
    ...audio,
    start,
    setSpeed(chosen: Speed) {
      setSpeed(chosen);
      listening.keepSpeed(chosen);
    },
    close() {
      keep(latest.current);
      audio.unload();
      listening.hold(null);
    },
    next,
    startNext() {
      if (next) start(next, remembered(next.id));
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
 * one paused, where this device left it, and the first press of play takes the player over (Q15).
 */
export function useLessonAudio(track: LessonTrack): AudioPlayer<LessonTrack> {
  const player = usePlayer();
  const offered = offeredPosition(useListening()[track.id]);
  const [chosen, setChosen] = React.useState<number | null>(null);
  if (player.state.track?.id === track.id) return player;

  const place = chosen ?? offered ?? 0;
  const seek = (position: number) => setChosen(clampPosition(position, track.duration));
  const play = () => player.start(track, place);
  return {
    ...player,
    state: {
      track,
      status: "paused",
      position: place,
      duration: track.duration,
      speed: player.state.speed,
      resumeFrom: chosen === null ? offered : null,
    },
    play,
    toggle: play,
    pause: () => {},
    seek,
    skip: (direction) => seek(place + direction * SKIP_SECONDS),
  };
}
