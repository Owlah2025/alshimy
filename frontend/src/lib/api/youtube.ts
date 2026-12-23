import { adminRequest } from "./admin";
import type { Series } from "./content";

/** The YouTube requests of the admin (`specs/004-youtube/contracts/http-api.md`). */

/** Why a video of a playlist makes no lesson (FR-003). */
export type LeftOut = "private" | "deleted" | "unlisted" | "not_embeddable" | "processing" | "live" | "repeated";

export type PreviewVideo = {
  youtube_id: string;
  position: number;
  /** Its number in the playlist's order, null when it is left out. */
  number: number | null;
  title: string | null;
  recorded_at: string | null;
  duration_sec: number | null;
  left_out: LeftOut | null;
  other_channel: boolean;
  used_in: { title: string; number: number | null } | null;
};

export type PlaylistPreview = {
  playlist_id: string;
  title: string;
  /** `ours` is null while the channel of the settings is not known. */
  channel: { id: string; title: string; ours: boolean | null };
  total: number;
  importable: number;
  newest_first: boolean;
  existing_series: { id: string; title: string } | null;
  videos: PreviewVideo[];
};

export type PlaylistImport = {
  playlist_id: string;
  from_end: boolean;
  title: string;
  category_id: string;
  status: Series["status"];
  award_type: Series["award_type"];
  sync_enabled: boolean;
};

export type ImportResult = {
  series: Series;
  imported: number;
  left_out: number;
  /** The numbers of the lessons whose description held a telephone number or a WhatsApp link. */
  without_description: number[];
};

export type SyncResult = { added: number; hidden: number; updated: number; left_out: number };

export type LinkCheck = {
  youtube_id: string;
  title: string | null;
  duration_sec: number | null;
  playable: boolean;
  /** YouTube does not tell a private video from one that is not there: both are `deleted`. */
  reason: Exclude<LeftOut, "repeated" | "unlisted" | "private"> | null;
};

/** Without a question there are no lessons in it. */
export type UnfoundVideos = {
  /** How many the daily check hides by itself in a day. */
  limit: number;
  /** A lecture has no series and no number. */
  lessons: { id: string; series_title: string | null; number: number | null; title: string }[];
};

export const youTubeApi = {
  /** Whether the site can play the video of a link. */
  check: (url: string) => adminRequest<LinkCheck>("POST", "/youtube/video-checks", { body: { url } }),
  preview: (url: string) => adminRequest<PlaylistPreview>("POST", "/youtube/playlist-previews", { body: { url } }),
  import: (body: PlaylistImport) => adminRequest<ImportResult>("POST", "/youtube/series-imports", { body }),
  sync: (seriesID: string) => adminRequest<SyncResult>("POST", `/series/${seriesID}/sync`),
  /** Hides the lessons whose videos are still missing, unless there are more of them than `expected`. */
  confirmMissing: (seriesID: string, expected: number) =>
    adminRequest<{ hidden: number }>("POST", `/series/${seriesID}/confirm-missing`, { body: { expected } }),
  /** The lessons and lectures of the whole site that the daily check did not hide, because they are too many. */
  missing: () => adminRequest<UnfoundVideos>("GET", "/youtube/missing"),
  confirmAllMissing: (expected: number) =>
    adminRequest<{ hidden: number }>("POST", "/youtube/confirm-missing", { body: { expected } }),
};
