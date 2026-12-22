import type { LessonTrack } from "@/components/player/player-provider";
import type { PublicFile } from "./public-types";

type Playback = {
  id: string;
  series_id: string | null;
  title: string;
  subtitle: string;
  url: string;
  audio: PublicFile;
  duration_sec: number | null;
};

/**
 * Asks for the lesson that this device remembers, as it is now (FR-005): `"gone"` when it is not public
 * any more, null when nobody answered. No cookie is sent: the site does not learn who listens (`BR-D3`).
 */
export async function readPlayback(id: string): Promise<LessonTrack | "gone" | null> {
  try {
    const response = await fetch(`/api/v1/items/${encodeURIComponent(id)}/playback`, { cache: "no-store", credentials: "omit" });
    if (response.status === 404) return "gone";
    if (!response.ok) return null;
    const lesson = (await response.json()) as Playback;
    return {
      id: lesson.id,
      url: lesson.audio.url,
      duration: lesson.duration_sec,
      title: lesson.title,
      subtitle: lesson.subtitle,
      href: lesson.url,
      seriesID: lesson.series_id,
    };
  } catch {
    return null;
  }
}
