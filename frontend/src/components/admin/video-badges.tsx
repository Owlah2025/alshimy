"use client";

import { Badge } from "@/components/ui/badge";
import type { Item } from "@/lib/api/content";
import { videoLength } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";
import type { FilmView } from "@/lib/upload/film-view";
import { FileName } from "./file-name";
import { useFilmView } from "./own-video-field";

const copy = strings.content.ownVideo;

type Look = { label: string; variant: "category" | "pending" | "failed" };

function lookOf(view: FilmView): Look | null {
  switch (view.kind) {
    case "none":
      return null;
    case "queued":
    case "sending":
    case "theirs":
      return view.kind === "theirs" && view.upload.status === "stopped"
        ? { label: copy.badges.stopped, variant: "pending" }
        : { label: copy.badges.sending, variant: "category" };
    case "stopped":
    case "away":
      return { label: copy.badges.stopped, variant: "pending" };
    case "checking":
      return { label: copy.badges.checking, variant: "category" };
    case "waiting":
      return { label: copy.badges.waiting, variant: "category" };
    case "preparing":
      return { label: copy.badges.preparing(view.percent), variant: "category" };
    case "no_sound":
      return { label: copy.badges.silent, variant: "pending" };
    case "failed":
    case "refused":
      return { label: copy.badges.failed, variant: "failed" };
  }
}

/** The video of a lesson in a table (D15, D17): what it shows, and beside it a film on its way. */
export function VideoBadges({ item, onTint = false }: { item: Item; onTint?: boolean }) {
  const look = lookOf(useFilmView(item));
  const seconds = item.own_video?.duration_sec ?? item.video_duration_sec;
  return (
    <>
      {item.video_source === "youtube" ? (
        <Badge size="sm" className="px-2" variant="youtube">
          {strings.content.series.video.youtube}
        </Badge>
      ) : null}
      {item.video_source === "r2" ? (
        <Badge size="sm" className="px-2" variant="completed">
          {copy.badges.ready}
        </Badge>
      ) : null}
      {item.video_source !== "none" && seconds !== null ? <span>{videoLength(seconds)}</span> : null}
      {look ? (
        <Badge size="sm" variant={look.variant} className={onTint && look.variant === "pending" ? "bg-card px-2" : "px-2"} data-testid="film-badge">
          {look.label}
        </Badge>
      ) : null}
    </>
  );
}

/** Whether a table has a badge for the video of this lesson. */
export function useHasVideoBadge(item: Item): boolean {
  return useFilmView(item).kind !== "none" || item.video_source !== "none";
}

/** «الصوت» in the table of lessons (D16): a file by hand, the sound of our film, or neither yet. */
export function SoundCell({ item }: { item: Item }) {
  const view = useFilmView(item);
  if (item.audio) {
    return (
      <>
        <FileName name={item.audio.filename ?? "MP3"} /> {strings.content.series.uploaded}
      </>
    );
  }
  if (item.sound === "video") return copy.sound.video;
  if (["queued", "sending", "stopped", "away", "theirs", "checking", "waiting", "preparing"].includes(view.kind)) return copy.sound.later;
  return strings.content.series.noMedia;
}
