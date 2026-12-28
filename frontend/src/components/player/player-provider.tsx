"use client";

import * as React from "react";
import { useSite } from "@/components/site-provider";
import { readNextLesson, readPlayback } from "@/lib/api/playback";
import { goOnFrom, handOver } from "@/lib/player/handover";
import { listening, offeredPosition, type Medium } from "@/lib/player/listening-store";
import { clampPosition, hasMoved, isRunning, SKIP_SECONDS, type KeptPlace, type PlayerState, type Speed, type Track } from "@/lib/player/machine";
import { listenToLockScreen, showLesson, showPlace } from "@/lib/player/media-session";
import { countPlay } from "@/lib/player/plays";
import { openTabsChannel, type TabsChannel } from "@/lib/player/tabs-channel";
import { useAccountListening } from "./use-account-listening";
import { useFilm, type FilmPlayer, type FilmTrack } from "./use-film";
import { useListening } from "./use-listening";
import { soundFile, useMedia, type MediaPlayer } from "./use-media";

/** A lesson, as the player and the device's lock screen show it. */
export type LessonTrack = Track & {
  title: string;
  subtitle: string;
  href: string;
  seriesID: string | null;
  medium: Medium;
  /** The sound was made from the film of the lesson, so a place in the one is the same place in the other (FR-028). */
  oneRecording: boolean;
};

/** A recording that is no lesson: the sheikh's answer (spec 006). It has no memory, no speed and no small player. */
export type Guest = Pick<MediaPlayer, "play" | "pause" | "skip" | "seek"> & { title: string };

/** The sound, which goes on from page to page, and the film of ours on this page. One of them plays at a time. */
type Player = MediaPlayer<LessonTrack, HTMLAudioElement> & {
  /** Plays a lesson from a place, instead of the one before it. It must run inside the press itself. */
  start: (track: LessonTrack, position: number) => void;
  /** Lets go of the lesson; its place stays remembered. */
  close: () => void;
  /** After the end of a lesson, the one to offer; it never starts by itself (FR-024). */
  next: LessonTrack | null;
  startNext: () => void;
  film: FilmPlayer & {
    /** Plays a film from where this device left it, which is the answer. Inside the press itself. */
    start: (film: FilmTrack) => number;
    /** Lets go of the film. Its place stays remembered, also in the sound that the small player holds of it. */
    close: () => void;
  };
  /** «صوت فقط»: the sound takes over from the film of the lesson. Inside the press itself. */
  listenInstead: (sound: LessonTrack) => void;
  /** A guest plays now: the lessons pause, in the other tabs too, and it has the lock screen until one of them plays again. */
  lend: (guest: Guest) => void;
  /** The guest is gone. */
  takeBack: (guest: Guest) => void;
};

const PlayerContext = React.createContext<Player | null>(null);

/** How often the place is written down while the sound plays. */
const KEEP_EVERY_SECONDS = 5;

const remembered = ({ id, medium, oneRecording }: LessonTrack) => offeredPosition(listening.all()[id], medium, oneRecording) ?? 0;

const lockScreen = () => navigator.mediaSession as MediaSession | undefined;

/**
 * Keeps the place on the device: every five seconds, at every pause, and when the page goes away. Once for each place: a
 * tab that only holds a lesson does not write over what another tab heard since, nor the sound over its film.
 */
function useKeeper<T extends LessonTrack, E extends HTMLMediaElement>({ state, now }: MediaPlayer<T, E>) {
  const kept = React.useRef<KeptPlace | null>(null);
  /** Another player keeps this place already. */
  const settle = React.useCallback(() => {
    const { track, position, status } = now();
    kept.current = track && { id: track.id, position, ended: status === "ended" };
  }, [now]);
  const keep = React.useCallback(() => {
    const { track, position, duration, resumeFrom } = now();
    if (!track || resumeFrom !== null || !hasMoved(kept.current, now())) return;
    settle();
    listening.keep(track, position, duration);
  }, [now, settle]);

  const { track, status } = state;
  const step = Math.floor(state.position / KEEP_EVERY_SECONDS);
  React.useEffect(() => keep(), [keep, step, status, track]);
  React.useEffect(() => {
    // A phone can end a page in the background without another word, so its going there counts too.
    const hide = () => document.visibilityState === "hidden" && keep();
    window.addEventListener("pagehide", keep);
    document.addEventListener("visibilitychange", hide);
    return () => {
      keep();
      window.removeEventListener("pagehide", keep);
      document.removeEventListener("visibilitychange", hide);
    };
  }, [keep]);
  return { keep, settle };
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
 * which stays while the visitor goes from page to page, and so does the sound. The film of a lesson (spec 005) is
 * here too, although its `<video>` stands on the lesson's page: the lock screen, the other tabs and "one thing plays
 * at a time" have one owner, and it is whichever of the two played last (FR-029).
 */
export function PlayerProvider({ children }: { children: React.ReactNode }) {
  const { sheikhName } = useSite();
  const audio = useMedia<LessonTrack, HTMLAudioElement>(soundFile);
  const film = useFilm();
  const sound = useKeeper(audio);
  const picture = useKeeper(film);
  const { load, now: heard, seek: moveSound, pause: pauseSound, setSpeed: setSoundSpeed } = audio;
  const { now: watched, unload: unloadFilm, pause: pauseFilm, setSpeed: setFilmSpeed } = film;
  const next = useNextLesson(audio.state);

  const setSpeed = React.useCallback(
    (speed: Speed) => {
      setSoundSpeed(speed);
      setFilmSpeed(speed);
    },
    [setSoundSpeed, setFilmSpeed],
  );
  React.useEffect(() => setSpeed(listening.speed()), [setSpeed]);
  // What the last visit left in the player, paused at its place, if it is still public (FR-005).
  React.useEffect(() => {
    const id = listening.held();
    if (id === null) return;
    let left = false;
    void readPlayback(id).then((answer) => {
      // Somebody can have signed out meanwhile, and the lesson with them.
      if (left || answer === null || listening.held() !== id) return;
      if (answer === "gone") listening.forget(id);
      else if (heard().track === null) load(answer, remembered(answer));
    });
    return () => {
      left = true;
    };
  }, [load, heard]);
  // The next visit finds the lesson again, unless it was heard to its end.
  const { track: held, status: heldStatus } = audio.state;
  React.useEffect(() => {
    if (held) listening.hold(heldStatus === "ended" ? null : held.id);
  }, [held, heldStatus]);

  // Whichever of the two played last has the lock screen and the tabs.
  const filmRuns = isRunning(film.state);
  const soundRuns = isRunning(audio.state);
  const [last, setLast] = React.useState<Medium>("audio");
  if (filmRuns && !soundRuns && last !== "video") setLast("video");
  if (soundRuns && !filmRuns && last !== "audio") setLast("audio");
  const owner = last === "video" && film.state.track ? film : audio;
  const { track, duration, speed } = owner.state;
  const running = isRunning(owner.state);
  const playing = owner.state.status === "playing" ? track?.id : undefined;
  React.useEffect(() => {
    if (playing !== undefined) countPlay(playing);
  }, [playing]);

  // One thing plays at a time over all the tabs (FR-018).
  const tabs = React.useRef<TabsChannel | null>(null);
  const guest = React.useRef<Guest | null>(null);
  const [guestTitle, setGuestTitle] = React.useState<string | null>(null);
  React.useEffect(() => {
    const channel = openTabsChannel(() => {
      pauseSound();
      pauseFilm();
      guest.current?.pause();
    });
    tabs.current = channel;
    return () => channel.close();
  }, [pauseSound, pauseFilm]);
  const receive = React.useCallback((next: Guest | null) => {
    if (guest.current !== next) guest.current?.pause();
    guest.current = next;
    setGuestTitle(next && next.title);
  }, []);
  const lend = React.useCallback(
    (next: Guest) => {
      pauseSound();
      pauseFilm();
      receive(next);
      tabs.current?.take();
    },
    [pauseSound, pauseFilm, receive],
  );
  const takeBack = React.useCallback((gone: Guest) => guest.current === gone && receive(null), [receive]);
  React.useEffect(() => {
    if (!running) return;
    receive(null);
    tabs.current?.take();
  }, [running, receive]);

  // The same function always, because the panel of the film calls it when it goes away.
  const { keep: keepFilm } = picture;
  const { settle: settleSound } = sound;
  const closeFilm = React.useCallback(() => {
    const { track, position, status } = watched();
    if (!track) return;
    keepFilm();
    unloadFilm();
    if (!track.oneRecording || heard().track?.id !== track.id || isRunning(heard())) return;
    // The small player goes on where the film stopped. That is still a place in the film, not something heard.
    moveSound(status === "ended" ? 0 : position);
    settleSound();
  }, [watched, keepFilm, unloadFilm, heard, moveSound, settleSound]);

  const player: Player = {
    ...audio,
    play() {
      pauseFilm();
      audio.play();
    },
    toggle: () => (isRunning(heard()) ? pauseSound() : player.play()),
    retry() {
      pauseFilm();
      audio.retry();
    },
    start(lesson, position) {
      sound.keep();
      load(lesson, position);
      // A lesson that the player holds already ignores the place it is loaded with.
      moveSound(position);
      player.play();
    },
    setSpeed(chosen: Speed) {
      setSpeed(chosen);
      listening.keepSpeed(chosen);
    },
    close() {
      sound.keep();
      audio.unload();
      listening.hold(null);
    },
    next,
    startNext() {
      if (next) player.start(next, remembered(next));
    },
    film: {
      ...film,
      start(lesson) {
        pauseSound();
        sound.keep();
        const place = goOnFrom(heard(), lesson) ?? remembered(lesson);
        film.load(lesson, place);
        film.play();
        return place;
      },
      play() {
        pauseSound();
        film.play();
      },
      toggle: () => (isRunning(watched()) ? pauseFilm() : player.film.play()),
      retry() {
        pauseSound();
        film.retry();
      },
      setSpeed: (chosen) => player.setSpeed(chosen),
      close: closeFilm,
    },
    listenInstead(lesson) {
      const { place, play } = handOver(watched(), lesson);
      player.film.close();
      if (!play) return;
      const own = heard().track?.id === lesson.id ? heard().position : remembered(lesson);
      player.start(lesson, place ?? own);
    },
    lend,
    takeBack,
  };

  useAccountListening({
    running: soundRuns || filmRuns,
    close() {
      closeFilm();
      player.close();
    },
    goOn() {
      const { track, position } = heard();
      const place = track && offeredPosition(listening.all()[track.id], "audio", track.oneRecording);
      if (place !== null && place !== Math.floor(position)) audio.restore(place);
    },
  });

  // The lock screen and the headset (FR-020).
  const controls = React.useRef(player.film as Pick<Player, "play" | "pause" | "skip" | "seek">);
  React.useEffect(() => {
    controls.current = owner === film ? player.film : player;
  });
  React.useEffect(() => {
    const onIt = () => guest.current ?? controls.current;
    return listenToLockScreen(lockScreen(), {
      play: () => onIt().play(),
      pause: () => onIt().pause(),
      skip: (direction) => onIt().skip(direction),
      seek: (position) => onIt().seek(position),
    });
  }, []);
  React.useEffect(() => {
    const lesson = track && { title: track.title, series: track.subtitle, sheikh: sheikhName };
    showLesson(lockScreen(), guestTitle === null ? lesson : { title: guestTitle, series: "", sheikh: sheikhName });
  }, [track, sheikhName, guestTitle]);
  const { now } = owner;
  const step = Math.floor(owner.state.position / KEEP_EVERY_SECONDS);
  React.useEffect(() => {
    // The browser finds out by itself how far a guest is.
    const hasIt = guestTitle === null && track !== null;
    showPlace(lockScreen(), hasIt ? { running, position: now().position, duration, speed } : null);
  }, [track, running, duration, speed, step, now, guestTitle]);

  return (
    <PlayerContext.Provider value={player}>
      {children}
      <audio preload="metadata" {...audio.element} data-testid="audio" />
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
export function useLessonAudio(track: LessonTrack): MediaPlayer<LessonTrack, HTMLAudioElement> {
  const player = usePlayer();
  const offered = offeredPosition(useListening()[track.id], "audio", track.oneRecording);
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
