import { accountMark, checkAccount } from "../identity/account-mark";
import { ACCOUNT_LISTENING_KEY, LISTENING_KEY, PLAYER_KEY } from "./listening-keys";
import { SPEEDS, type Speed } from "./machine";
import type { Quality } from "./quality-state";

/**
 * What this device remembers of listening (spec 003, data-model.md "On the device"; FR-021, FR-022): how
 * far each lesson was heard, what the small player held, and the speed. Without an account it never leaves
 * the device (`BR-D3`). While a student is signed in there is a second box, of the account, which `listening-sync.ts`
 * fills and sends (spec 007, research R7); which of the two is used is decided here and nowhere else. A private window can refuse any access to the storage, and anything can be written there by
 * hand, so every read is checked, every access is wrapped, and without a storage the player only forgets.
 */
export { ACCOUNT_LISTENING_KEY, LISTENING_KEY, PLAYER_KEY };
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

/**
 * What the account has not heard yet of a lesson: the sound `a`, the film `v` and the mark `h`, each with the moment of its
 * change. Null is a moment that nobody knows: the account takes such a place only when it has none.
 */
type Unsent = { a?: number | null; v?: number | null; h?: number };
type Kept = Listened & { u?: Unsent };
type Box = Readonly<Record<string, Kept>>;

/** Who is signed in on this device (`identity/account-mark.ts`). */
export type Account = {
  mark: () => string | null;
  /** False when what this tab holds is not for the box that is there now. */
  check: () => boolean;
};
const NOBODY: Account = { mark: () => null, check: () => true };

/** Seconds, and seconds ago: no clock of a device is sent. */
type Moved = { sec: number; duration: number; ago: number | null };
/** `POST /me/listening` (contracts/http-api.md). */
export type Change = { item: string; sound: Moved | null; film: Moved | null; heard: { value: boolean; ago: number } | null };
type Spot = { sec: number; duration: number };
/** `GET /me/listening`. */
export type Place = { item: string; series: string | null; sound: Spot | null; film: Spot | null; last: "sound" | "film"; heard: boolean; at: string };
/** One call, and what exactly it says, so that a change made meanwhile is not taken for sent. */
export type Batch = { changes: Change[]; moments: Record<string, Unsent> };

/** How many lessons are remembered; the oldest go first. */
const LIMIT = 500;
const ACCOUNT_LIMIT = 2000;
/** The most lessons in one call. */
export const BATCH = 200;
/** The API takes no longer place; it is far beyond every recording. */
const MOST_SECONDS = 1_000_000;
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

/** What is not sent yet, or nothing when it is broken: the place itself still counts. */
function unsentOf(value: unknown): Unsent | undefined {
  if (!isRecord(value)) return undefined;
  const moment = (number: unknown) => typeof number === "number" && Number.isFinite(number);
  const { a, v, h } = value;
  const known: Unsent = {
    ...(a === null || moment(a) ? { a: a as number | null } : {}),
    ...(v === null || moment(v) ? { v: v as number | null } : {}),
    ...(moment(h) ? { h: h as number } : {}),
  };
  return Object.keys(known).length > 0 ? known : undefined;
}

/** The moment of a change: never the same twice, because a call knows by it what it said and what came after it. */
const after = (last: number | null | undefined, now: number) => Math.max(now, (last ?? 0) + 1);

function kept({ u, ...lesson }: Kept, unsent: Unsent | undefined): Kept {
  return unsent && Object.keys(unsent).length > 0 ? { ...lesson, u: unsent } : lesson;
}

/**
 * A lesson of the visitor's own box as it goes into the account at signing in (Q4, research R7). It has one time: that is of
 * the mark when it was heard, else of the place that was used last. A place under 10 seconds says nothing, so a lesson that
 * was only marked does not take 30:00 of the phone away.
 */
function joining(lesson: Listened): Unsent {
  const { p, v = 0, done, at, film } = lesson;
  return {
    ...(p >= STARTED_SECONDS ? { a: done || film ? null : at } : {}),
    ...(v >= STARTED_SECONDS ? { v: !done && film ? at : null } : {}),
    ...(done ? { h: at } : {}),
  };
}

/** What the account knows of a lesson, as if this device had heard it. A cleared place is 0 of 0. */
function heardElsewhere({ series, sound, film, last, heard, at }: Place, clock: number): Kept {
  const watched = film && (film.sec > 0 || film.duration > 0);
  return {
    s: series,
    p: sound?.sec ?? 0,
    d: sound?.duration ?? 0,
    ...(watched ? { v: film.sec, w: film.duration } : {}),
    ...(watched && last === "film" ? { film: true as const } : {}),
    done: heard,
    at: (Date.parse(at) || 0) + clock,
  };
}

/** The same with what was not sent yet, which is newer than anything the account can say. */
function withUnsent(known: Kept, own: Kept): Kept {
  const { a, v, h } = own.u ?? {};
  const places = {
    ...(a === undefined ? { p: known.p, d: known.d } : { p: own.p, d: own.d }),
    ...(v === undefined ? { v: known.v, w: known.w } : { v: own.v, w: own.w }),
  };
  const usedHere = typeof a === "number" || typeof v === "number";
  const film = usedHere ? own.film : known.film;
  const { v: place, w: length, ...sound } = places;
  return {
    s: known.s,
    ...sound,
    ...(place === undefined ? {} : { v: place, w: length }),
    ...(film ? { film } : {}),
    done: h === undefined ? known.done : own.done,
    at: Math.max(known.at, own.at),
    u: own.u,
  };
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

export function createListeningStore(open: () => Store, account: Account = NOBODY) {
  const listeners = new Set<() => void>();
  const senders = new Set<() => void>();
  const fetched = new Set<() => void>();
  let source: string | null = null;
  let box: Box = NOTHING;
  let shown: Listening = NOTHING;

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

  const signedIn = () => account.mark() !== null;

  /** The box in use, as it is stored. The one of an account that is not there yet begins with the visitor's own. */
  function current(): Box {
    const own = signedIn();
    const stored = own ? read(ACCOUNT_LISTENING_KEY) : null;
    const joins = own && stored === null;
    const text = own && !joins ? stored : read(LISTENING_KEY);
    const now = `${own ? (joins ? "joins" : "account") : "visitor"} ${text}`;
    if (now === source) return box;
    source = now;
    const value = parse(text);
    const lessons = isRecord(value) ? Object.entries(value).filter((entry): entry is [string, Listened] => isListened(entry[1])) : [];
    const entries = lessons.map(([id, lesson]): [string, Kept] => {
      const plain = lesson as Kept;
      return [id, kept(plain, joins ? joining(plain) : own ? unsentOf(plain.u) : undefined)];
    });
    // The account never hears of a lesson that has nothing to say.
    box = Object.fromEntries(joins ? entries.filter(([, { u }]) => u) : entries);
    shown = Object.fromEntries(Object.entries(box).map(([id, { u: _unsent, ...lesson }]) => [id, lesson]));
    return box;
  }

  /** The same object until something changes, as `useSyncExternalStore` asks. */
  function all(): Listening {
    current();
    return shown;
  }

  /** What was not sent yet is never dropped for something newer. */
  function save(next: Box): void {
    const own = signedIn();
    const entries = Object.entries(next).sort(([, a], [, b]) => Number(b.u !== undefined) - Number(a.u !== undefined) || b.at - a.at);
    write(own ? ACCOUNT_LISTENING_KEY : LISTENING_KEY, JSON.stringify(Object.fromEntries(entries.slice(0, own ? ACCOUNT_LIMIT : LIMIT))));
    announce();
  }

  function change(id: string, next: Listened, unsent: Unsent): void {
    save({ ...current(), [id]: kept(next, signedIn() ? unsent : undefined) });
    if (signedIn()) senders.forEach((sender) => sender());
  }

  /**
   * A call is over. The server counts a change back from when the call came in, which can be as late as now. What changed here
   * meanwhile must not count as older than that, or the account would refuse it: so it changed now.
   */
  function over({ moments }: Batch, now: number, arrived: boolean): void {
    if (!account.check() || !signedIn()) return;
    const next = Object.entries(current()).map(([id, lesson]): [string, Kept] => {
      const sent = moments[id];
      if (!sent || !lesson.u) return [id, lesson];
      const rest = Object.entries(lesson.u).flatMap(([part, moment]): [string, number | null][] => {
        if (sent[part as keyof Unsent] === moment) return arrived ? [] : [[part, moment]];
        return [[part, moment === null ? null : Math.max(moment, now)]];
      });
      return [id, kept(lesson, Object.fromEntries(rest))];
    });
    save(Object.fromEntries(next));
  }

  function announce(): void {
    account.check();
    listeners.forEach((listener) => listener());
  }

  return {
    all,

    /** Told when this tab has something for the account. */
    onUnsent(listener: () => void): () => void {
      senders.add(listener);
      return () => void senders.delete(listener);
    },

    /** Told when the places of the account came in: a lesson can have gone on elsewhere. */
    onFetched(listener: () => void): () => void {
      fetched.add(listener);
      return () => void fetched.delete(listener);
    },

    /** Whether something waits to be sent. A mark was pressed; a place moves by itself. */
    waiting(): "mark" | "place" | null {
      const lessons = signedIn() ? Object.values(current()).filter(({ u }) => u) : [];
      if (lessons.some(({ u }) => u?.h !== undefined)) return "mark";
      return lessons.length > 0 ? "place" : null;
    },

    /** The next call. A clock that was put back meanwhile says "now". */
    unsent(most = BATCH, now = Date.now()): Batch {
      const batch: Batch = { changes: [], moments: {} };
      if (!signedIn()) return batch;
      const ago = (moment: number) => Math.max(0, now - moment) / 1000;
      const moved = (moment: number | null | undefined, sec = 0, duration = 0): Moved | null =>
        moment === undefined ? null : { sec: Math.min(sec, MOST_SECONDS), duration: Math.min(duration, MOST_SECONDS), ago: moment === null ? null : ago(moment) };
      for (const [item, { p, d, v, w, done, u }] of Object.entries(current())) {
        if (!u) continue;
        batch.changes.push({ item, sound: moved(u.a, p, d), film: moved(u.v, v, w), heard: u.h === undefined ? null : { value: done, ago: ago(u.h) } });
        batch.moments[item] = u;
        if (batch.changes.length === most) break;
      }
      return batch;
    },

    /** The account has it now, except for what changed again since. */
    told: (batch: Batch, now = Date.now()): void => over(batch, now, true),

    /** A call without an answer. The account can have it all the same. */
    missed: (batch: Batch, now = Date.now()): void => over(batch, now, false),

    /** What the account knows takes the place of what this device had, except for what was not sent yet. `clock`: how far this device is ahead of the server. */
    fill(places: Place[], clock = 0): void {
      if (!account.check() || !signedIn()) return;
      const waiting = Object.entries(current()).filter(([, { u }]) => u);
      const next = new Map(places.map((place) => [place.item, heardElsewhere(place, clock)]));
      for (const [id, own] of waiting) {
        const known = next.get(id);
        next.set(id, known ? withUnsent(known, own) : own);
      }
      save(Object.fromEntries(next));
      fetched.forEach((listener) => listener());
    },

    subscribe(listener: () => void): () => void {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },

    /** Another tab wrote something, or signed out. */
    announce,

    /**
     * Remembers the place in the sound of a lesson or in its film; the other one keeps its own. A lesson that was
     * hardly begun leaves no trace. Watching to the end counts as heard.
     */
    keep(item: { id: string; seriesID: string | null; medium?: Medium }, position: number, duration: number | null, now = Date.now()): void {
      if (!account.check()) return;
      const before = current()[item.id];
      if (!before && position < STARTED_SECONDS) return;
      const { film, u, ...places } = before ?? { film: undefined, u: undefined, p: 0, d: 0 };
      const watched = item.medium === "video";
      const length = duration ?? (watched ? places.w : places.d) ?? 0;
      const heard = length > 0 && position >= length * HEARD_PART;
      const place = Math.floor(position);
      const used = watched ? { v: place, w: Math.floor(length), film: true as const } : { p: place, d: Math.floor(length) };
      const news = { ...u, [watched ? "v" : "a"]: after(watched ? u?.v : u?.a, now), ...(heard && !before?.done ? { h: after(u?.h, now) } : {}) };
      change(item.id, { ...places, ...used, s: item.seriesID, done: heard || (before?.done ?? false), at: now }, news);
    },

    /** «علّم كمسموع», and its taking back, which also forgets both places. */
    mark(item: { id: string; seriesID: string | null }, heard: boolean, duration: number | null, now = Date.now()): void {
      if (!account.check()) return;
      const before = current()[item.id];
      const { u, ...places } = heard && before ? before : { u: undefined, p: 0 };
      change(item.id, { ...places, s: item.seriesID, d: Math.floor(duration ?? before?.d ?? 0), done: heard, at: now }, { ...u, h: after(before?.u?.h, now) });
    },

    /** A lesson that is not public any more (FR-005). */
    forget(id: string): void {
      if (!account.check()) return;
      const { [id]: gone, ...rest } = current();
      if (this.held() === id) this.hold(null);
      if (gone) save(rest);
      else announce();
    },

    /** The lesson the player holds, for the next visit. Only its id: its title is asked of the server again. */
    held(): string | null {
      const value = parse(read(PLAYER_KEY));
      return isRecord(value) && typeof value.id === "string" ? value.id : null;
    },
    hold(id: string | null): void {
      if (!account.check()) return;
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

export const listening = createListeningStore(() => window.localStorage, { mark: accountMark, check: checkAccount });
