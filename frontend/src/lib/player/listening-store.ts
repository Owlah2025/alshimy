import { SPEEDS, type Speed } from "./machine";

/**
 * What this device remembers of listening (spec 003, data-model.md "On the device"; FR-021, FR-022): how
 * far each lesson was heard, what the small player held, and the speed. It never leaves the device
 * (`BR-D3`). A private window can refuse any access to the storage, and anything can be written there by
 * hand, so every read is checked, every access is wrapped, and without a storage the player only forgets.
 */
export const LISTENING_KEY = "alshimy.listening.v1";
export const PLAYER_KEY = "alshimy.player.v1";
export const SPEED_KEY = "alshimy.speed.v1";

/** `s` series or null, `p` the place and `d` the length in seconds, `done` heard, `at` the time of the last change. */
export type Listened = { s: string | null; p: number; d: number; done: boolean; at: number };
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
  const { s, p, d, done, at } = value;
  const length = (number: unknown) => typeof number === "number" && Number.isFinite(number) && number >= 0;
  return (s === null || typeof s === "string") && length(p) && length(d) && typeof done === "boolean" && length(at);
}

/** Whether a lesson was begun. A mark that was taken back clears the place, and with it this. */
export function isStarted(listened: Listened | undefined): boolean {
  return listened !== undefined && listened.p >= STARTED_SECONDS;
}

/** Where to go on in a lesson, or null when there is nothing worth offering. */
export function offeredPosition(listened: Listened | undefined): number | null {
  if (!listened || !isStarted(listened)) return null;
  return listened.p <= listened.d - ENDING_SECONDS ? listened.p : null;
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

    /** Remembers the place in a lesson. A lesson that was hardly begun leaves no trace. */
    keep(item: { id: string; seriesID: string | null }, position: number, duration: number | null, now = Date.now()): void {
      const before = all()[item.id];
      if (!before && position < STARTED_SECONDS) return;
      const length = duration ?? before?.d ?? 0;
      const heard = length > 0 && position >= length * HEARD_PART;
      change(item.id, { s: item.seriesID, p: Math.floor(position), d: Math.floor(length), done: heard || (before?.done ?? false), at: now });
    },

    /** «علّم كمسموع», and its taking back, which also forgets the place. */
    mark(item: { id: string; seriesID: string | null }, heard: boolean, duration: number | null, now = Date.now()): void {
      const before = all()[item.id];
      change(item.id, { s: item.seriesID, p: heard ? (before?.p ?? 0) : 0, d: Math.floor(duration ?? before?.d ?? 0), done: heard, at: now });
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
  };
}

export const listening = createListeningStore(() => window.localStorage);
