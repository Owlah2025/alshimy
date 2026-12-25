import type { FilmLevel } from "@/lib/api/public-types";

/**
 * Which level of a film the visitor wants (spec 005, FR-026; research R1, R12). It is a thing apart from the level
 * that is playing: hls.js changes levels by itself, and Gradex once took such a change for a choice of the visitor.
 * So nothing the player reports comes in here; only a press changes the choice.
 */
export type Quality = "auto" | number;

/** What a visitor can choose. A film with one level leaves nothing to choose. */
export function qualityChoices(levels: readonly FilmLevel[]): Quality[] {
  return levels.length < 2 ? [] : ["auto", ...levels.map((level) => level.lines)];
}

/**
 * What the button names and the player follows: the choice of this device, unless this film has no such level. The
 * device keeps its choice then, for the next film that has it.
 */
export function shownQuality(chosen: Quality, levels: readonly FilmLevel[]): Quality {
  return qualityChoices(levels).includes(chosen) ? chosen : "auto";
}

/** Apple's own player says nothing about levels and takes no choice, so it gets the list of that level alone. */
export function appleAddress(film: { url: string; levels: readonly FilmLevel[] }, chosen: Quality): string {
  const quality = shownQuality(chosen, film.levels);
  return film.levels.find((level) => level.lines === quality)?.url ?? film.url;
}

/**
 * The place of that level in hls.js's own list, which is sorted another way than ours and is empty until the film's
 * list was read. -1 is its word for "choose yourself".
 */
export function hlsLevel(film: { levels: readonly FilmLevel[] }, chosen: Quality, loaded: readonly string[]): number {
  const quality = shownQuality(chosen, film.levels);
  const wanted = film.levels.find((level) => level.lines === quality);
  return wanted ? loaded.indexOf(wanted.url) : -1;
}
