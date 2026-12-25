import { adminRequest } from "./admin";
import type { LeftOut } from "./youtube";

/** The content admin's records and requests (`specs/002-content-admin/contracts/http-api.md`). */

export type PublishState = "draft" | "published" | "hidden";
export type VideoSource = "none" | "youtube" | "r2";

export type StoredFile = {
  asset_id: string;
  filename: string | null;
  content_type: string;
  size_bytes: number;
  duration_sec: number | null;
  url: string | null;
};

/** Our film in its lesson. Both addresses are public files, so an admin can watch it before it is published. */
export type OwnVideo = {
  asset_id: string;
  filename: string;
  size_bytes: number;
  duration_sec: number;
  url: string;
  /** Null for a film without any sound. */
  sound_url: string | null;
  levels: ("720" | "480")[];
  original_deleted_on: string | null;
  original_goes_on: string | null;
};

export type VideoUploadStatus = "uploading" | "stopped" | "checking" | "waiting" | "preparing" | "no_sound" | "failed";

/** A film on its way to its lesson (`specs/005-own-video/contracts/http-api.md`, *upload*). */
export type VideoUpload = {
  asset_id: string;
  filename: string;
  size_bytes: number;
  status: VideoUploadStatus;
  percent: number | null;
  /** How many films are prepared first. */
  before: number | null;
  reason: string | null;
  retryable: boolean;
  /** False for the upload of another admin, who can only take it away. */
  mine: boolean;
  resume: { client_request_id: string; expires_at: string } | null;
  url: string | null;
};

export type LessonVideoUpload = {
  item_id: string;
  series_id: string | null;
  series_title: string | null;
  number: number | null;
  title: string;
  upload: VideoUpload;
};

export type Term = {
  id: string;
  name: string;
  slug: string;
  version: number;
  usage_count: number;
  deleted_usage_count: number;
};

/** The two vocabularies: علوم and the types of standalone items. */
export type Vocabulary = "categories" | "item-types";

export type Attachment = {
  id: string;
  item_id: string;
  title: string;
  version: number;
  file: StoredFile | null;
};

export type Item = {
  id: string;
  series_id: string | null;
  number: number | null;
  item_type_id: string | null;
  item_type_name: string | null;
  category_id: string | null;
  category_name: string | null;
  title: string;
  slug: string | null;
  description: string;
  recorded_at: string;
  duration_sec: number | null;
  /** From YouTube, null until the site has asked. */
  video_duration_sec: number | null;
  video_source: VideoSource;
  youtube_video_id: string | null;
  youtube_url: string | null;
  /** The link that it had before our film took its place. */
  previous_youtube_url: string | null;
  audio: StoredFile | null;
  /** Where its sound comes from: a file by hand, or our film. */
  sound: "file" | "video" | null;
  own_video: OwnVideo | null;
  video_upload: VideoUpload | null;
  state: PublishState;
  hidden_reason: string | null;
  /** What happened to its video, until an admin has decided about it. */
  review_reason: ReviewReason | null;
  /** Whether its title, description and date still come from YouTube. */
  follows_youtube: boolean;
  version: number;
  attachments: Attachment[];
};

export type ReviewReason = "video_gone" | "video_back" | "not_embeddable";
export type VideoDecision = "publish" | "audio_only" | "keep_hidden";

export type ItemInput = Partial<{
  number: number;
  item_type_id: string;
  category_id: string;
  slug: string;
  title: string;
  description: string;
  recorded_at: string;
  video_source: VideoSource;
  youtube_url: string;
  /** Our film that another source takes away. Without it the server refuses, so nobody takes one away unseen. */
  own_video_asset_id: string;
  audio_asset_id: string | null;
}>;

export type Series = {
  id: string;
  title: string;
  slug: string;
  description: string;
  category_id: string;
  category_name: string;
  status: "ongoing" | "completed";
  award_type: "none" | "certificate" | "ijazah";
  state: PublishState;
  sync_enabled: boolean;
  sync_problem: SyncProblem | null;
  /** How many of its lessons have a `review_reason`. */
  needs_review: number;
  /** Whether so many videos are missing that an admin is asked first. */
  missing_held: boolean;
  version: number;
  lesson_count: number;
  published_lesson_count: number;
  last_lesson_on: string | null;
  cover: StoredFile | null;
  matn: StoredFile | null;
  lessons?: Item[];
  /** Only when one series is read; null for a series that was not imported. */
  youtube: SeriesYouTube | null;
  /** Only when one series is read, and only while `missing_held`. */
  missing: { held_since: string; lessons: { id: string; number: number; title: string }[] } | null;
};

/** Why the last sync failed (`specs/004-youtube/data-model.md`). */
export type SyncProblem = "playlist_gone" | "quota" | "unavailable" | "key_refused" | "too_long";

export type SeriesYouTube = {
  playlist_url: string;
  sync_enabled: boolean;
  from_end: boolean;
  last_synced_at: string | null;
  next_sync_at: string | null;
  problem: SyncProblem | null;
  left_out: { youtube_id: string; title: string | null; reason: Exclude<LeftOut, "repeated"> }[];
};

export type SeriesInput = Partial<{
  title: string;
  slug: string;
  description: string;
  category_id: string;
  status: Series["status"];
  award_type: Series["award_type"];
  cover_asset_id: string | null;
  matn_asset_id: string | null;
  sync_enabled: boolean;
}>;

export type TrashEntry = {
  kind: "series" | "lesson" | "item";
  id: string;
  title: string;
  number: number | null;
  series_title: string | null;
  lesson_count: number;
  deleted_at: string;
  deleted_by_name: string;
  days_left: number;
  version: number;
};

type Versioned = { id: string; version: number };

export const contentApi = {
  createTerm: (kind: Vocabulary, name: string) => adminRequest<Term>("POST", `/${kind}`, { body: { name } }),
  renameTerm: (kind: Vocabulary, term: Versioned, name: string) =>
    adminRequest<Term>("PATCH", `/${kind}/${term.id}`, { body: { name }, version: term.version }),
  orderTerms: (kind: Vocabulary, ids: string[]) =>
    adminRequest<{ data: Term[] }>("POST", `/${kind}/order`, { body: { ids } }).then((body) => body.data),
  deleteTerm: (kind: Vocabulary, term: Versioned) =>
    adminRequest<null>("DELETE", `/${kind}/${term.id}`, { version: term.version }),

  getSeries: (id: string) => adminRequest<Series>("GET", `/series/${id}`),
  createSeries: (body: SeriesInput) => adminRequest<Series>("POST", "/series", { body }),
  updateSeries: (series: Versioned, body: SeriesInput) =>
    adminRequest<Series>("PATCH", `/series/${series.id}`, { body, version: series.version }),
  setSeriesState: (series: Versioned, state: PublishState) =>
    adminRequest<Series>("POST", `/series/${series.id}/state`, { body: { state }, version: series.version }),
  deleteSeries: (series: Versioned) =>
    adminRequest<null>("DELETE", `/series/${series.id}`, { version: series.version }),
  restoreSeries: (series: Versioned) =>
    adminRequest<Series>("POST", `/series/${series.id}/restore`, { version: series.version }),
  createLesson: (seriesID: string, body: ItemInput) =>
    adminRequest<Item>("POST", `/series/${seriesID}/lessons`, { body }),
  swapLessons: (seriesID: string, a: Versioned, b: Versioned) =>
    adminRequest<Series>("POST", `/series/${seriesID}/lessons/swap`, {
      body: { a: { id: a.id, version: a.version }, b: { id: b.id, version: b.version } },
    }),

  getItem: (id: string) => adminRequest<Item>("GET", `/items/${id}`),
  createItem: (body: ItemInput) => adminRequest<Item>("POST", "/items", { body }),
  updateItem: (item: Versioned, body: ItemInput) =>
    adminRequest<Item>("PATCH", `/items/${item.id}`, { body, version: item.version }),
  setItemState: (item: Versioned, state: PublishState) =>
    adminRequest<Item>("POST", `/items/${item.id}/state`, { body: { state }, version: item.version }),
  reviewVideo: (item: Versioned, decision: VideoDecision) =>
    adminRequest<Item>("POST", `/items/${item.id}/video-review`, { body: { decision }, version: item.version }),
  deleteItem: (item: Versioned) => adminRequest<null>("DELETE", `/items/${item.id}`, { version: item.version }),
  restoreItem: (item: Versioned) =>
    adminRequest<Item>("POST", `/items/${item.id}/restore`, { version: item.version }),

  videoUploads: () => adminRequest<{ data: LessonVideoUpload[] }>("GET", "/video-uploads").then((body) => body.data),
  removeVideoUpload: (itemID: string, assetID: string) =>
    adminRequest<null>("DELETE", `/items/${itemID}/video-upload/${assetID}`),
  /** Puts a film without any sound into a lesson that visitors saw once. */
  acceptVideo: (itemID: string, assetID: string) => adminRequest<Item>("POST", `/items/${itemID}/video-upload/${assetID}/acceptance`),
  /** Prepares a film again whose bytes are all there. */
  retryVideo: (assetID: string) => adminRequest<unknown>("POST", `/uploads/${assetID}/retry`),

  addAttachment: (itemID: string, body: { asset_id: string; title: string }) =>
    adminRequest<Item>("POST", `/items/${itemID}/attachments`, { body }),
  renameAttachment: (attachment: Versioned, title: string) =>
    adminRequest<Item>("PATCH", `/attachments/${attachment.id}`, { body: { title }, version: attachment.version }),
  removeAttachment: (attachment: Versioned) =>
    adminRequest<null>("DELETE", `/attachments/${attachment.id}`, { version: attachment.version }),
  orderAttachments: (itemID: string, ids: string[]) =>
    adminRequest<Item>("POST", `/items/${itemID}/attachments/order`, { body: { ids } }),
};
