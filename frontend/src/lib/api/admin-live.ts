import { adminRequest } from "./admin";
import type { LiveStream } from "./public-types";

/** The live requests of the admin (`specs/004-youtube/contracts/http-api.md`). */

export const platforms = ["youtube", "facebook", "telegram", "other"] as const;
export type Platform = (typeof platforms)[number];

/** A stream that an admin put on the site. */
export type ManualStream = {
  id: string;
  platform: Platform;
  url: string;
  embed_url: string | null;
  show_as: LiveStream["show_as"];
  title: string | null;
  /** The admin's name. */
  started_by: string;
  started_at: string;
  ends_at: string;
};

export type Detection = {
  /** False while the site has no key for YouTube. */
  connected: boolean;
  /** The channel of the settings, once YouTube has found it. */
  channel: { title: string } | null;
  channel_problem: ChannelProblem | null;
  /** `unknown` when the last good check is old. */
  state: "live" | "not_live" | "unknown";
  title: string | null;
  checked_at: string | null;
  /** Why the last check failed. */
  problem: string | null;
};

export type ChannelProblem = "no_link" | "link_not_understood" | "channel_not_found";

export type LiveStatus = {
  detection: Detection;
  manual: ManualStream | null;
  /** What the site shows now. */
  shown: LiveStream | null;
  usage: { units: number; limit: number; resets_at: string };
};

export type ManualInput = { platform: Platform; url: string; title: string; show_as?: LiveStream["show_as"] };

export const liveApi = {
  status: () => adminRequest<LiveStatus>("GET", "/live"),
  /** How a stream would be shown. Nothing is stored. */
  preview: (input: ManualInput) =>
    adminRequest<Pick<ManualStream, "embed_url" | "show_as">>("POST", "/live/previews", { body: input }),
  start: (input: ManualInput) => adminRequest<ManualStream>("POST", "/live/manual", { body: input }),
  /** Answers the whole screen as it is now. */
  stop: (id: string) => adminRequest<LiveStatus>("POST", `/live/manual/${id}/stop`),
};
