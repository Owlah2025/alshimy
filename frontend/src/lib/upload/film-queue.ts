import { ProblemError } from "../api/problem";
import { checkFilm, sendFilm, UploadError, type UploadDeps } from "./upload";

/**
 * The films that this browser sends (spec 005, FR-005), one after the other. They belong to the admin
 * area and not to a form, so an admin can go on with other work; `upload-provider.tsx` holds the queue.
 *
 * The first film of the queue is the one that is sent. When it stops, by a press or because the
 * connection did not come back, the others wait: they would meet the same connection, and whoever
 * presses «وقّف» wants the line free.
 */

export type FilmJobStatus =
  /** Another film is sent first. */
  | "queued"
  | "sending"
  /** Stopped by a press, or by a connection that did not come back. What arrived is kept. */
  | "stopped"
  /** The server has every byte. */
  | "sent"
  /** It cannot go on: refused, or the lesson no longer waits for it. */
  | "failed";

export type FilmJob = {
  itemID: string;
  /** The page of its lesson. */
  href: string;
  name: string;
  size: number;
  status: FilmJobStatus;
  sentBytes: number;
  /** Known once the server has opened the upload, for one that goes on from the start. */
  assetID: string | null;
  error: unknown;
};

/** An upload that the server has already: its number and its film. */
type Begun = { requestID: string; assetID: string };

type Entry = FilmJob & { file: File; requestID?: string };

/** How long the line at the bottom says that a film arrived. */
export const SENT_NOTE_MS = 5_000;

export class FilmQueue {
  private entries: Entry[] = [];
  private running: { itemID: string; stop: AbortController; done: Promise<void> } | null = null;
  private readonly listeners = new Set<() => void>();
  private view: readonly FilmJob[] = [];
  /** Films that ended since the queue was empty the last time, for «1 من 3». */
  private ended = 0;

  constructor(
    private readonly deps: UploadDeps,
    /** The server has something new about the film of a lesson. */
    private readonly onServerChange: (itemID: string) => void = () => undefined,
  ) {}

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => void this.listeners.delete(listener);
  };

  /** The same array until something changes. */
  readonly jobs = (): readonly FilmJob[] => this.view;

  jobOf(itemID: string): FilmJob | null {
    return this.view.find((job) => job.itemID === itemID) ?? null;
  }

  /** Which film of how many is the first one that has not ended. */
  get position(): { at: number; of: number } {
    const open = this.entries.filter(isOpen).length;
    return { at: this.ended + Math.min(open, 1), of: this.ended + open };
  }

  /** Whether closing the page would stop something. */
  get busy(): boolean {
    return this.entries.some((entry) => entry.status === "sending" || entry.status === "queued");
  }

  /**
   * Adds a film for a lesson, in place of an earlier one for the same lesson. `goesOn` is an upload that
   * began before, here or on another device. A file that is no film is refused before it is added.
   */
  async add(film: { itemID: string; href: string; file: File; goesOn?: Begun }): Promise<void> {
    await checkFilm(film.file);
    await this.halt(film.itemID);
    const { itemID, href, file, goesOn } = film;
    if (!this.entries.some(isOpen)) this.ended = 0;
    this.entries = this.entries.filter((entry) => entry.itemID !== film.itemID);
    this.entries.push({
      itemID,
      href,
      file,
      requestID: goesOn?.requestID,
      name: file.name,
      size: file.size,
      status: "queued",
      sentBytes: 0,
      assetID: goesOn?.assetID ?? null,
      error: null,
    });
    this.changed();
    this.next();
  }

  async pause(itemID: string): Promise<void> {
    const entry = this.find(itemID);
    if (entry?.status !== "sending") return;
    entry.status = "stopped";
    this.changed();
    await this.halt(itemID);
  }

  goOn(itemID: string): void {
    const entry = this.find(itemID);
    if (entry?.status !== "stopped") return;
    entry.status = "queued";
    entry.error = null;
    this.changed();
    this.next();
  }

  /** Lets go of a film. Taking it from its lesson on the server is the caller's request. */
  async drop(itemID: string): Promise<void> {
    await this.halt(itemID);
    this.entries = this.entries.filter((entry) => entry.itemID !== itemID);
    this.changed();
    this.next();
  }

  /** Stops everything, for a session that ends. */
  stopAll(): void {
    for (const entry of this.entries) if (entry.status === "sending" || entry.status === "queued") entry.status = "stopped";
    this.changed();
    this.running?.stop.abort(new Error("stopped"));
  }

  private find(itemID: string): Entry | undefined {
    return this.entries.find((entry) => entry.itemID === itemID);
  }

  private async halt(itemID: string): Promise<void> {
    if (this.running?.itemID !== itemID) return;
    this.running.stop.abort(new Error("stopped"));
    await this.running.done;
  }

  private changed(): void {
    this.view = this.entries.map((entry) => ({
      itemID: entry.itemID,
      href: entry.href,
      name: entry.name,
      size: entry.size,
      status: entry.status,
      sentBytes: entry.sentBytes,
      assetID: entry.assetID,
      error: entry.error,
    }));
    for (const listener of this.listeners) listener();
  }

  /** Begins the first film, unless one is being sent or the first one stands still. */
  private next(): void {
    if (this.running) return;
    const entry = this.entries.find(isOpen);
    if (entry?.status !== "queued") return;
    const stop = new AbortController();
    entry.status = "sending";
    this.running = { itemID: entry.itemID, stop, done: this.send(entry, stop.signal) };
    this.changed();
  }

  private async send(entry: Entry, signal: AbortSignal): Promise<void> {
    try {
      entry.assetID = await sendFilm(
        this.deps,
        entry.file,
        {
          itemID: entry.itemID,
          requestID: entry.requestID,
          onOpened: ({ requestID, assetID }) => {
            entry.requestID = requestID;
            entry.assetID = assetID;
            this.onServerChange(entry.itemID);
          },
        },
        (bytes) => {
          entry.sentBytes = bytes;
          if (entry.status === "sending") this.changed();
        },
        signal,
      );
      entry.status = "sent";
      this.ended += 1;
      this.deps.after(SENT_NOTE_MS, () => {
        this.entries = this.entries.filter((film) => film !== entry);
        this.changed();
      });
    } catch (error) {
      if (!signal.aborted) {
        entry.error = error;
        entry.status = canGoOn(error) ? "stopped" : "failed";
        if (entry.status === "failed") this.ended += 1;
      }
    }
    this.running = null;
    this.changed();
    this.onServerChange(entry.itemID);
    this.next();
  }
}

function isOpen(film: FilmJob): boolean {
  return film.status !== "sent" && film.status !== "failed";
}

/** Whether the same file can go on from where it is: the connection, the server or the session was the reason. */
function canGoOn(error: unknown): boolean {
  if (error instanceof UploadError) return error.code === "INTERRUPTED";
  return !(error instanceof ProblemError) || error.problem.status === 401 || error.problem.status >= 500;
}
