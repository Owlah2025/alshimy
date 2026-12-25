import { SPEEDS, type Speed } from "./machine";
import type { Quality } from "./quality-state";

/**
 * What this device remembers of listening (spec 003, data-model.md "On the device"; FR-021, FR-022): how
 * far each lesson was heard, what the small player held, and the speed. It never leaves the device
 * (`BR-D3`). A private window can refuse any access to the storage, and anything can be written there by
 * hand, so every read is checked, every access is wrapped, and without a storage the player only forgets.
 */
export const LISTENING_KEY = "alshimy.listening.v1";
export const PLAYER_KEY = "alshimy.player.v1";
export const SPEED_KEY = "alshimy.speed.v1";
export const QUALITY_KEY = "alshimy.quality.v1";

/** What a lesson is followed with. */
export type Medium = "audio" | "video";

/**
 * `s` series or null, `p` the place and `d` the length in seconds, `done` heard, `at` the time of the last change.
 *
 * Our own film (spec 005, research R12) has a place `v` and a length `w` of its own, because a sound file by hand can
 * begin elsewhere; `film` says that it was used last. An entry from before has none of them: it is about the sound.
 */
export type Listened = { s: string | null; p: number; d: number; done: boolean; at: number; v?: number; w?: number; film?: true };
export type Listening = Readonly<Record<string, Listened>>;

/** How many lessons are remembered; the oldest go first. */
const LIMIT = 500;
/** A lesson counts as started, and is offered again, after this much of it … */
const STARTED_SECONDS = 10;
/** … and up to this much before its end. */
const ENDING_SECONDS = 30;
/** The part of a lesson that makes it heard. */
const HEARD_PART = 0.95;

/** What a device remembers that never listened, and what the server knows of any device. */
export const NOTHING: Listening = Object.freeze({});

type Store = Pick<Storage, "getItem" | "setItem" | "removeItem">;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isListened(value: unknown): value is Listened {
  if (!isRecord(value)) return false;
  const { s, p, d, done, at, v = 0, w = 0, film = true } = value;
  const length = (number: unknown) => typeof number === "number" && Number.isFinite(number) && number >= 0;
  return (s === null || typeof s === "string") && [p, d, at, v, w].every(length) && typeof done === "boolean" && film === true;
}

/** Whether a lesson was begun. A mark that was taken back clears the place, and with it this. */
export function isStarted(listened: Listened | undefined): boolean {
  return listened !== undefined && Math.max(listened.p, listened.v ?? 0) >= STARTED_SECONDS;
}

/** The film or the sound, whichever this device used last. */
const lastUsed = (listened: Listened | undefined): Medium => (listened?.film ? "video" : "audio");

/**
 * Where to go on in a lesson, or null when there is nothing worth offering. When the sound came from the film, both
 * are one recording, and both offer the place of what was used last.
 */
export function offeredPosition(listened: Listened | undefined, medium: Medium = "audio", oneRecording = false): number | null {
  if (!listened) return null;
  const { p, d, v = 0, w = 0 } = listened;
  const [place, length] = (oneRecording ? lastUsed(listened) : medium) === "video" ? [v, w] : [p, d];
  return place >= STARTED_SECONDS && place <= length - ENDING_SECONDS ? place : null;
}

/** Whether a lesson with a video opens on «صوت فقط»: when its sound was left in the middle, and not its film after that. */
export function opensOnSound(listened: Listened | undefined, film: { soundIsFromVideo: boolean } | null): boolean {
  if (film && lastUsed(listened) === "video") return false;
  return offeredPosition(listened, "audio", film?.soundIsFromVideo) !== null;
}

export function createListeningStore(open: () => Store) {
  const listeners = new Set<() => void>();
  let text: string | null = null;
  let parsed: Listening = NOTHING;

  function read(key: string): string | null {
    try {
      return open().getItem(key);
    } catch {
      return null;
    }
  }

  function write(key: string, value: string | null): void {
    try {
      if (value === null) open().removeItem(key);
      else open().setItem(key, value);
    } catch {
      // Full, or refused: the lesson plays, and is not remembered.
    }
  }

  function parse(value: string | null): unknown {
    try {
      return JSON.parse(value ?? "null");
    } catch {
      return null;
    }
  }

  /** The same object until something changes, as `useSyncExternalStore` asks. */
  function all(): Listening {
    const stored = read(LISTENING_KEY);
    if (stored !== text) {
      text = stored;
      const value = parse(stored);
      parsed = isRecord(value) ? Object.fromEntries(Object.entries(value).filter((entry): entry is [string, Listened] => isListened(entry[1]))) : NOTHING;
    }
    return parsed;
  }

  function change(id: string, next: Listened): void {
    const entries = Object.entries({ ...all(), [id]: next });
    entries.sort(([, a], [, b]) => b.at - a.at);
    write(LISTENING_KEY, JSON.stringify(Object.fromEntries(entries.slice(0, LIMIT))));
    announce();
  }

  function announce(): void {
    listeners.forEach((listener) => listener());
  }

  return {
    all,

    subscribe(listener: () => void): () => void {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },

    /** Another tab wrote something. */
    announce,

    /**
     * Remembers the place in the sound of a lesson or in its film; the other one keeps its own. A lesson that was
     * hardly begun leaves no trace. Watching to the end counts as heard.
     */
    keep(item: { id: string; seriesID: string | null; medium?: Medium }, position: number, duration: number | null, now = Date.now()): void {
      const before = all()[item.id];
      if (!before && position < STARTED_SECONDS) return;
      const { film, ...places } = before ?? { film: undefined, p: 0, d: 0 };
      const watched = item.medium === "video";
      const length = duration ?? (watched ? places.w : places.d) ?? 0;
      const heard = length > 0 && position >= length * HEARD_PART;
      const place = Math.floor(position);
      const used = watched ? { v: place, w: Math.floor(length), film: true as const } : { p: place, d: Math.floor(length) };
      change(item.id, { ...places, ...used, s: item.seriesID, done: heard || (before?.done ?? false), at: now });
    },

    /** «علّم كمسموع», and its taking back, which also forgets both places. */
    mark(item: { id: string; seriesID: string | null }, heard: boolean, duration: number | null, now = Date.now()): void {
      const before = all()[item.id];
      const places = heard && before ? before : { p: 0 };
      change(item.id, { ...places, s: item.seriesID, d: Math.floor(duration ?? before?.d ?? 0), done: heard, at: now });
    },

    /** A lesson that is not public any more (FR-005). */
    forget(id: string): void {
      const { [id]: gone, ...rest } = all();
      if (gone) write(LISTENING_KEY, JSON.stringify(rest));
      if (this.held() === id) this.hold(null);
      announce();
    },

    /** The lesson the player holds, for the next visit. Only its id: its title is asked of the server again. */
    held(): string | null {
      const value = parse(read(PLAYER_KEY));
      return isRecord(value) && typeof value.id === "string" ? value.id : null;
    },
    hold(id: string | null): void {
      write(PLAYER_KEY, id === null ? null : JSON.stringify({ id }));
    },

    speed(): Speed {
      const value = Number(read(SPEED_KEY));
      return SPEEDS.find((speed) => speed === value) ?? 1;
    },
    keepSpeed(speed: Speed): void {
      write(SPEED_KEY, String(speed));
    },

    /** The quality of films (FR-026). Whether a film has it is asked of the film (`shownQuality`). */
    quality(): Quality {
      const lines = Number(read(QUALITY_KEY));
      return Number.isInteger(lines) && lines > 0 ? lines : "auto";
    },
    keepQuality(quality: Quality): void {
      write(QUALITY_KEY, String(quality));
    },
  };
}

export const listening = createListeningStore(() => window.localStorage);
