/**
 * What the audio player knows, without React and without the `<audio>` element (spec 003, research R8),
 * so that its rules can be tested alone. The element does the playing: its events come in here, and
 * `components/player/use-media.ts` carries out what a press asks for. Our own film follows the same rules (spec 005).
 */

/** The order of the speed button (Lesson artboard). */
export const SPEEDS = [1, 1.25, 1.5, 1.75, 2, 0.75] as const;
export type Speed = (typeof SPEEDS)[number];

/** How far «رجوع 15 ثانية» and «تقديم 15 ثانية» go. */
export const SKIP_SECONDS = 15;

export type Track = {
  id: string;
  url: string;
  /** Null while nobody has measured the file; the element then says it. */
  duration: number | null;
};

export type PlayerStatus = "paused" | "loading" | "playing" | "ended" | "error";

export type PlayerState<T extends Track = Track> = {
  track: T | null;
  status: PlayerStatus;
  position: number;
  duration: number | null;
  speed: Speed;
  /** Where the last visit stopped, until the sound plays or moves: «هنكمّل من 12:40» (D5). */
  resumeFrom: number | null;
};

export type PlayerEvent<T extends Track = Track> =
  /** Another lesson takes the player, which holds one at a time (FR-018). */
  | { type: "load"; track: T; position?: number }
  /** The player lets go of its lesson. */
  | { type: "unload" }
  | { type: "play" }
  | { type: "retry" }
  | { type: "seek"; position: number }
  | { type: "speed"; speed: Speed }
  /** Another device went on since: the place to go on from, unless this one plays (spec 007, FR-013). */
  | { type: "restore"; position: number }
  /** What the element reports. */
  | { type: "playing" }
  | { type: "waiting" }
  | { type: "paused" }
  | { type: "time"; position: number }
  | { type: "duration"; duration: number }
  | { type: "ended" }
  | { type: "failed" };

export const initialPlayer: PlayerState<never> = { track: null, status: "paused", position: 0, duration: null, speed: 1, resumeFrom: null };

/** A place inside the sound: never before its start, never after its end. */
export function clampPosition(position: number, duration: number | null): number {
  const latest = duration ?? Number.POSITIVE_INFINITY;
  return Math.max(0, Math.min(position, latest));
}

export function nextSpeed(speed: Speed): Speed {
  return SPEEDS[(SPEEDS.indexOf(speed) + 1) % SPEEDS.length];
}

/** Whether the big button pauses: also while the sound is still on its way. */
export function isRunning(state: PlayerState): boolean {
  return state.status === "playing" || state.status === "loading";
}

/** A place that was written down. */
export type KeptPlace = { id: string; position: number; ended: boolean };

/**
 * Whether the lesson is somewhere else than what was written down last. An element tells its place once more after its
 * pause, a part of a second further. Written down when the page goes away, hours later, that would count as heard then,
 * and hide where another device went on since (spec 007, FR-013).
 */
export function hasMoved(kept: KeptPlace | null, { track, position, status }: PlayerState): boolean {
  if (track === null) return false;
  return kept?.id !== track.id || kept.ended !== (status === "ended") || Math.abs(kept.position - position) >= 1;
}

export function reducePlayer<T extends Track>(state: PlayerState<T>, event: PlayerEvent<T>): PlayerState<T> {
  if (event.type === "load") {
    const { track, position = 0 } = event;
    if (state.track?.id === track.id && state.track.url === track.url) return state;
    const place = clampPosition(position, track.duration);
    return { ...state, track, status: "paused", position: place, duration: track.duration, resumeFrom: place > 0 ? place : null };
  }
  if (event.type === "unload") return { ...initialPlayer, speed: state.speed };
  if (event.type === "speed") return { ...state, speed: event.speed };
  if (state.track === null) return state;

  switch (event.type) {
    case "play":
      return { ...state, status: "loading", position: state.status === "ended" ? 0 : state.position, resumeFrom: null };
    case "retry":
      return state.status === "error" ? { ...state, status: "loading" } : state;
    case "seek": {
      const position = clampPosition(event.position, state.duration);
      return { ...state, position, status: state.status === "ended" ? "paused" : state.status, resumeFrom: null };
    }
    case "restore": {
      const position = clampPosition(event.position, state.duration);
      return state.status === "paused" ? { ...state, position, resumeFrom: position } : state;
    }
    case "playing":
      return { ...state, status: "playing" };
    case "waiting":
      return state.status === "playing" ? { ...state, status: "loading" } : state;
    case "paused":
      // After the end and after a failure the element pauses too; that says nothing new.
      return isRunning(state) ? { ...state, status: "paused" } : state;
    case "time":
      // A source that failed goes back to 0; the place is kept for the retry.
      return state.status === "error" ? state : { ...state, position: clampPosition(event.position, state.duration) };
    case "duration":
      return Number.isFinite(event.duration) && event.duration > 0 ? { ...state, duration: event.duration } : state;
    case "ended":
      return { ...state, status: "ended", position: state.duration ?? state.position };
    case "failed":
      return { ...state, status: "error" };
  }
}
