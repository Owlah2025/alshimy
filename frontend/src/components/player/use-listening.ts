"use client";

import * as React from "react";
import { readLessonIndex } from "@/lib/api/playback";
import type { LessonNumber } from "@/lib/api/public-types";
import { listening, NOTHING, type Listening } from "@/lib/player/listening-store";
import { seriesProgress, type SeriesProgress } from "@/lib/player/series-progress";

const nothing = () => NOTHING;

/** The questions on their way: the parts of one page that need the same index ask once. */
const asked = new Map<string, Promise<LessonNumber[] | null>>();
function indexOf(slug: string): Promise<LessonNumber[] | null> {
  const answer = asked.get(slug) ?? readLessonIndex(slug).finally(() => asked.delete(slug));
  asked.set(slug, answer);
  return answer;
}

/** What this device remembers of listening. The page the server sends knows nothing of it, so it shows first. */
export function useListening(): Listening {
  return React.useSyncExternalStore(listening.subscribe, listening.all, nothing);
}

/**
 * How far this device is in a series (FR-022). Null until it is known, and for a device that never listened to the
 * series, which asks nothing. The page may show 50 lessons of 120, so the count is over the series' index.
 */
export function useSeriesProgress({ id, slug }: { id: string; slug: string }): SeriesProgress | null {
  const all = useListening();
  const known = Object.values(all).some((lesson) => lesson.s === id);
  const [lessons, setLessons] = React.useState<LessonNumber[] | null>(null);
  React.useEffect(() => {
    if (!known) return;
    let left = false;
    void indexOf(slug).then((answer) => {
      if (!left) setLessons(answer);
    });
    return () => {
      left = true;
    };
  }, [known, slug]);
  return known && lessons ? seriesProgress(lessons, all) : null;
}
