import type { LessonTrack } from "@/components/player/player-provider";
import type { LessonNumber, PublicFile } from "./public-types";

type Playback = {
  id: string;
  series_id: string | null;
  title: string;
  subtitle: string;
  url: string;
  /** Null while the lesson has no sound. */
  audio: PublicFile | null;
  duration_sec: number | null;
  /** The sound was made from the film of the lesson (spec 005). */
  sound_is_from_video: boolean;
};

/**
 * Asks the API from the browser: `"gone"` when what is asked for is not public, null when nobody
 * answered. No cookie is sent: the site does not learn who listens (`BR-D3`).
 */
export async function getPublic<T>(path: string): Promise<T | "gone" | null> {
  try {
    const response = await fetch(`/api/v1${path}`, { cache: "no-store", credentials: "omit" });
    if (response.status === 404) return "gone";
    return response.ok ? ((await response.json()) as T) : null;
  } catch {
    return null;
  }
}

/**
 * The lesson that this device remembers, as it is now (FR-005). One that is public and has no sound for now is
 * like no answer: nothing is offered, and nothing is forgotten.
 */
export async function readPlayback(id: string): Promise<LessonTrack | "gone" | null> {
  const lesson = await getPublic<Playback>(`/items/${encodeURIComponent(id)}/playback`);
  if (lesson === null || lesson === "gone") return lesson;
  if (lesson.audio === null) return null;
  return {
    id: lesson.id,
    url: lesson.audio.url,
    duration: lesson.duration_sec,
    title: lesson.title,
    subtitle: lesson.subtitle,
    href: lesson.url,
    seriesID: lesson.series_id,
    medium: "audio",
    oneRecording: lesson.sound_is_from_video,
  };
}

/** Every public lesson of a series, in order, for the listening marks (research R8). `slug` is escaped here. */
export async function readLessonIndex(slug: string): Promise<LessonNumber[] | null> {
  const index = await getPublic<{ data: LessonNumber[] }>(`/series/${encodeURIComponent(slug)}/index`);
  return index === null || index === "gone" ? null : index.data;
}

type InSeries = Pick<LessonTrack, "id" | "seriesID" | "href">;

/** The id of the lesson after this one. Null after the last, and for a standalone item. */
async function readNextID({ id, seriesID, href }: InSeries): Promise<string | null> {
  if (seriesID === null) return null;
  const [, , series] = href.split("/");
  const lessons = await readLessonIndex(decodeURIComponent(series));
  const place = lessons?.findIndex((lesson) => lesson.id === id) ?? -1;
  return (place < 0 ? undefined : lessons?.[place + 1])?.id ?? null;
}

/** The lesson after this one, to offer at its end (FR-024). Null after the last, and for one without a sound. */
export async function readNextLesson(track: InSeries): Promise<LessonTrack | null> {
  const id = await readNextID(track);
  const playback = id === null ? null : await readPlayback(id);
  return playback === "gone" ? null : playback;
}

/** The page of the lesson after this one, to offer at the end of a film: also of one that has no sound. */
export async function readNextPage(track: InSeries): Promise<{ title: string; href: string } | null> {
  const id = await readNextID(track);
  const lesson = id === null ? null : await getPublic<Playback>(`/items/${encodeURIComponent(id)}/playback`);
  return lesson === null || lesson === "gone" ? null : { title: lesson.title, href: lesson.url };
}
