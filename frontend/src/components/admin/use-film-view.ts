"use client";

import type { Item } from "@/lib/api/content";
import { filmView, type FilmView } from "@/lib/upload/film-view";
import { useFilmJobs } from "@/lib/upload/upload-provider";

/** The film of one lesson as this browser and the server know it. */
export function useFilmView(item: Item | null): FilmView {
  const jobs = useFilmJobs();
  return filmView(item, item ? (jobs.find((job) => job.itemID === item.id) ?? null) : null);
}
