import { isStarted, type Listening } from "./listening-store";

/**
 * How far this device is in a series (spec 003, FR-022; research R8), counted over all its public
 * lessons, in their order. Ids are compared and not numbers, because an admin can swap numbers.
 */
export type SeriesProgress = {
  heard: number;
  total: number;
  /** The lesson to go on with: the first one not heard, or the first one of all after the last. */
  next: number;
  /** Whether that is going on, and not starting. */
  begun: boolean;
};

export function seriesProgress(lessons: { id: string; number: number }[], listening: Listening): SeriesProgress | null {
  if (lessons.length === 0) return null;
  const left = lessons.filter((lesson) => !listening[lesson.id]?.done);
  const next = left[0] ?? lessons[0];
  const heard = lessons.length - left.length;
  return {
    heard,
    total: lessons.length,
    next: next.number,
    begun: left.length > 0 && (heard > 0 || isStarted(listening[next.id])),
  };
}
