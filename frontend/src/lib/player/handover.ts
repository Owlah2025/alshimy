import { clampPosition, isRunning, type PlayerState } from "./machine";

type Lesson = { id: string; duration: number | null; oneRecording: boolean };

/**
 * From the film to «صوت فقط» (spec 005, FR-028). The sound that was made from the film has the same clock, so it goes
 * on at the second the film was at. A sound file by hand can begin elsewhere, so it keeps the place it had: `place` is
 * null then. Either way the sound plays when the film played.
 */
export function handOver(film: PlayerState, sound: Lesson): { place: number | null; play: boolean } {
  if (film.track?.id !== sound.id) return { place: null, play: false };
  return { place: sound.oneRecording ? clampPosition(film.position, sound.duration) : null, play: isRunning(film) };
}

/**
 * And back: where the film goes on when the player holds its own sound, or null where the memory decides
 * (`offeredPosition`). The memory offers no place in the first and the last seconds of a lesson, and it rounds. A sound
 * that nobody touched since the last visit says nothing new.
 */
export function goOnFrom(sound: PlayerState, film: Lesson): number | null {
  if (!film.oneRecording || sound.track?.id !== film.id || sound.status === "ended" || sound.resumeFrom !== null) return null;
  const place = clampPosition(sound.position, film.duration);
  return place > 0 && (film.duration === null || place < film.duration - 1) ? place : null;
}
