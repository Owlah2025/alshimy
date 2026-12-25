import { ProblemError } from "../api/problem";
import type { Item, LessonVideoUpload, VideoUpload } from "../api/content";

/** How often the server is asked about films on their way. */
export const WATCH_MS = 10_000;

export type WatchDeps = {
  /** Every film on its way. */
  load(): Promise<LessonVideoUpload[]>;
  read(itemID: string): Promise<Item>;
  after(ms: number, run: () => void): () => void;
};

/** What the page is told about one of its lessons. */
export type WatchNews = { itemID: string; upload: VideoUpload } | { itemID: string; item: Item };

/** Whether a film goes on without a press. A film that failed or waits for a yes does not. */
export function onItsWay(upload: VideoUpload | null): boolean {
  return upload !== null && upload.status !== "failed" && upload.status !== "no_sound";
}

/**
 * Follows the films of one page's lessons (spec 005, FR-006). It asks one question for all of them,
 * every 10 seconds, only while a film is on its way and the page is in front. A server that does not
 * answer changes nothing on the page: it is asked again. When a film leaves the answer, it arrived in
 * its lesson or was taken away, and that lesson is read.
 */
export class FilmWatch {
  /** Lesson → its film, as the page shows it. */
  private followed = new Map<string, string>();
  /** Lessons to read again, whatever they show. */
  private stale = new Set<string>();
  private inFront = false;
  private asking = false;
  private cancel: (() => void) | null = null;

  constructor(
    private readonly deps: WatchDeps,
    private readonly tell: (news: WatchNews) => void,
  ) {}

  /** The lessons of the page as they are now. */
  follow(items: readonly Item[]): void {
    this.followed = new Map(items.flatMap((item) => (onItsWay(item.video_upload) ? [[item.id, item.video_upload!.asset_id]] : [])));
    this.schedule(WATCH_MS);
  }

  /** The page came to the front, or left it. */
  show(inFront: boolean): void {
    if (this.inFront === inFront) return;
    this.inFront = inFront;
    this.schedule(0);
  }

  /** Something happened to the film of this lesson: read it now. */
  refresh(itemID: string): void {
    this.stale.add(itemID);
    this.unschedule();
    this.schedule(0);
  }

  stop(): void {
    this.inFront = false;
    this.unschedule();
  }

  private unschedule(): void {
    this.cancel?.();
    this.cancel = null;
  }

  private schedule(ms: number): void {
    const wanted = this.inFront && (this.followed.size > 0 || this.stale.size > 0);
    if (!wanted) return this.unschedule();
    if (this.asking || this.cancel) return;
    this.cancel = this.deps.after(ms, () => {
      this.cancel = null;
      void this.ask();
    });
  }

  private async ask(): Promise<void> {
    this.asking = true;
    const asked = new Map(this.followed);
    const read = new Set(this.stale);
    this.stale.clear();
    // A lesson that is read anyway needs no other question.
    const others = [...asked].filter(([itemID]) => !read.has(itemID));
    if (others.length > 0) {
      const films = await this.deps.load().catch(() => null);
      for (const [itemID, assetID] of films ? others : []) {
        // The page took another film for this lesson while the answer was on its way.
        if (this.followed.get(itemID) !== assetID) continue;
        const film = films!.find((candidate) => candidate.item_id === itemID);
        if (film) this.tell({ itemID, upload: film.upload });
        else read.add(itemID);
      }
    }
    for (const itemID of read) {
      const item = await this.deps.read(itemID).catch((error) => {
        // Gone, or not ours to read any more: nothing to ask again.
        if (!(error instanceof ProblemError) || error.problem.status >= 500) this.stale.add(itemID);
        return null;
      });
      if (item) this.tell({ itemID, item });
    }
    this.asking = false;
    this.schedule(WATCH_MS);
  }
}
