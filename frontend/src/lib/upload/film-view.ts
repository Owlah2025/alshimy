import type { Item, VideoSource, VideoUpload } from "../api/content";
import type { FilmJob } from "./film-queue";
import { UploadError } from "./upload";

/**
 * What the admin area says about the film of a lesson: the table's badge and the box in the form read
 * the same state. The server knows what arrived and what is prepared; how much of a film was sent, and
 * whether it can go on without choosing the file again, only this browser knows.
 */
export type FilmView = { overtaken: boolean } & (
  | { kind: "none" }
  /** This browser sends another film first. */
  | { kind: "queued" }
  | { kind: "sending" | "stopped"; fraction: number }
  /** Stopped, and this browser does not have the file at hand. */
  | { kind: "away"; upload: VideoUpload }
  /** Another admin sends it. */
  | { kind: "theirs"; upload: VideoUpload }
  | { kind: "checking" }
  | { kind: "waiting"; before: number }
  | { kind: "preparing"; percent: number }
  | { kind: "no_sound"; upload: VideoUpload }
  | { kind: "failed"; upload: VideoUpload }
  /** The upload ended before the server had a film to speak of. */
  | { kind: "refused"; error: unknown }
);

export function filmView(item: Pick<Item, "own_video" | "video_upload"> | null, job: FilmJob | null): FilmView {
  const upload = item?.video_upload ?? null;
  const known = job?.assetID ?? null;
  const same = upload !== null && upload.asset_id === known;
  // Another admin sent a film for this lesson after this browser had begun.
  const overtaken = known !== null && upload !== null && !same && !upload.mine && upload.status !== "failed";
  if (overtaken || !job) return { overtaken, ...serverView(upload) };
  const as = <T extends object>(view: T) => ({ overtaken: false, ...view });
  switch (job.status) {
    case "queued":
      return as({ kind: "queued" });
    case "sending":
    case "stopped":
      return as({ kind: job.status, fraction: job.size > 0 ? job.sentBytes / job.size : 0 });
    case "sent":
      if (item?.own_video?.asset_id === known) return as({ kind: "none" });
      return as(same && upload.status !== "uploading" && upload.status !== "stopped" ? serverView(upload) : { kind: "checking" });
    case "failed":
      return as(same && upload.status === "failed" ? serverView(upload) : { kind: "refused", error: job.error });
  }
}

type ServerView = FilmView extends infer V ? (V extends { overtaken: boolean } ? Omit<V, "overtaken"> : never) : never;

function serverView(upload: VideoUpload | null): ServerView {
  if (!upload) return { kind: "none" };
  switch (upload.status) {
    case "uploading":
    case "stopped":
      return { kind: upload.mine ? "away" : "theirs", upload };
    case "checking":
      return { kind: "checking" };
    case "waiting":
      return { kind: "waiting", before: upload.before ?? 0 };
    case "preparing":
      return { kind: "preparing", percent: upload.percent ?? 0 };
    case "no_sound":
    case "failed":
      return { kind: upload.status, upload };
  }
}

/** Whether a film takes the place of the lesson's video by itself, sooner or later. */
export function takesThePlace(view: FilmView): boolean {
  return !["none", "no_sound", "failed", "refused"].includes(view.kind);
}

/** Why an upload is over although nothing is wrong with the file. */
export function wasEnded(error: unknown): boolean {
  return error instanceof UploadError && error.code === "ENDED";
}

/**
 * The lesson with what is new about its video and sound. Everything else, and the version, stays as the
 * page has read it: a change by another admin in the meantime is still a conflict when the form is saved.
 */
export function withFilm(shown: Item, fresh: Item): Item {
  return {
    ...shown,
    video_source: fresh.video_source,
    youtube_video_id: fresh.youtube_video_id,
    youtube_url: fresh.youtube_url,
    previous_youtube_url: fresh.previous_youtube_url,
    own_video: fresh.own_video,
    video_upload: fresh.video_upload,
    sound: fresh.sound,
    duration_sec: fresh.duration_sec,
    video_duration_sec: fresh.video_duration_sec,
    review_reason: fresh.review_reason,
    follows_youtube: fresh.follows_youtube,
  };
}

type Source = { source: VideoSource; youtubeURL: string };

/**
 * The source in an open form when the lesson's own changes under it. Source and link are one choice:
 * whoever touched neither gets the new one, and whoever changed one of them keeps both as an edit.
 */
export function followSource<F extends Source>(form: F, before: Source, now: Source): F {
  const untouched = form.source === before.source && form.youtubeURL === before.youtubeURL;
  return untouched ? { ...form, source: now.source, youtubeURL: now.youtubeURL } : form;
}
