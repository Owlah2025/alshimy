"use client";

import * as React from "react";
import { contentApi, type Item } from "@/lib/api/content";
import { browserUploadDeps } from "./browser";
import { FilmQueue, type FilmJob } from "./film-queue";
import { withFilm } from "./film-view";
import { FilmWatch } from "./film-watch";
import { sha256OfBlob } from "./sha256";

type Heard<T, R = void> = (listener: (value: T) => R) => () => void;

type Uploads = {
  queue: FilmQueue;
  /** Something about the film of a lesson changed on the server through this browser. */
  changed: (itemID: string) => void;
  onChanged: Heard<string>;
  /** Opens a lesson on the page that is there, and answers whether it could. */
  open: (itemID: string) => boolean;
  onOpen: Heard<string, boolean>;
};

const UploadsContext = React.createContext<Uploads | null>(null);
const noJobs: readonly FilmJob[] = [];

/** The digest of a film in a thread of its own; on the page itself where a browser gives no thread. */
function digestInThread(file: Blob, signal: AbortSignal): Promise<string> {
  return new Promise((resolve, reject) => {
    const thread = new Worker(new URL("./sha256.worker.ts", import.meta.url));
    const stop = () => {
      thread.terminate();
      signal.removeEventListener("abort", ended);
    };
    const ended = () => {
      stop();
      reject(signal.reason);
    };
    const here = () => {
      stop();
      sha256OfBlob(file, signal).then(resolve, reject);
    };
    signal.addEventListener("abort", ended);
    thread.onerror = here;
    thread.onmessage = (event: MessageEvent<{ sha256?: string }>) => {
      if (!event.data.sha256) return here();
      stop();
      resolve(event.data.sha256);
    };
    thread.postMessage(file);
  });
}

/**
 * Holds the films that this browser sends, above every admin page (spec 005, FR-005). An admin goes on
 * working on other pages meanwhile; only closing the browser, or the end of the session, stops them.
 */
export function UploadProvider({ children }: { children: React.ReactNode }) {
  const [uploads] = React.useState<Uploads>(() => {
    const changeListeners = new Set<(itemID: string) => void>();
    const openers = new Set<(itemID: string) => boolean>();
    const heard = <T,>(listeners: Set<T>) => (listener: T) => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    };
    const changed = (itemID: string) => changeListeners.forEach((listener) => listener(itemID));
    return {
      queue: new FilmQueue(browserUploadDeps(digestInThread), changed),
      changed,
      onChanged: heard(changeListeners),
      open: (itemID) => [...openers].some((opener) => opener(itemID)),
      onOpen: heard(openers),
    };
  });
  const { queue } = uploads;

  React.useEffect(() => {
    const warn = (event: BeforeUnloadEvent) => {
      if (queue.busy) event.preventDefault();
    };
    window.addEventListener("beforeunload", warn);
    return () => {
      window.removeEventListener("beforeunload", warn);
      queue.stopAll();
    };
  }, [queue]);

  return <UploadsContext.Provider value={uploads}>{children}</UploadsContext.Provider>;
}

export function useUploads(): Uploads {
  const uploads = React.useContext(UploadsContext);
  if (!uploads) throw new Error("useUploads needs the admin layout");
  return uploads;
}

/** The films that this browser sends, the one that is sent now first. */
export function useFilmJobs(): readonly FilmJob[] {
  const { queue } = useUploads();
  return React.useSyncExternalStore(queue.subscribe, queue.jobs, () => noJobs);
}

/** Whether closing this tab would stop a film. */
export function useSendingFilms(): boolean {
  return useFilmJobs().some((job) => job.status === "sending" || job.status === "queued");
}

/** Keeps the films of the lessons on a page as the server has them. `put` changes one lesson. */
export function useFilms(items: readonly Item[], put: (itemID: string, change: (item: Item) => Item) => void): void {
  const { onChanged } = useUploads();
  const latest = React.useRef({ items, put });
  React.useEffect(() => {
    latest.current = { items, put };
  });
  const [watch] = React.useState(
    () =>
      new FilmWatch(
        {
          load: contentApi.videoUploads,
          read: contentApi.getItem,
          after: (ms, run) => {
            const timer = window.setTimeout(run, ms);
            return () => window.clearTimeout(timer);
          },
        },
        (news) =>
          latest.current.put(news.itemID, (item) => ("item" in news ? withFilm(item, news.item) : { ...item, video_upload: news.upload })),
      ),
  );
  React.useEffect(() => watch.follow(items), [watch, items]);
  React.useEffect(() => {
    const look = () => watch.show(document.visibilityState === "visible");
    look();
    document.addEventListener("visibilitychange", look);
    const forget = onChanged((itemID) => {
      if (latest.current.items.some((item) => item.id === itemID)) watch.refresh(itemID);
    });
    return () => {
      document.removeEventListener("visibilitychange", look);
      forget();
      watch.stop();
    };
  }, [watch, onChanged]);
}
