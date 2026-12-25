import type Hls from "hls.js";
import type { FilmLevel } from "@/lib/api/public-types";
import { appleAddress, hlsLevel, type Quality } from "../../lib/player/quality-state";

/**
 * How a film gets into a `<video>`, for Apple's own player and for hls.js (spec 005, research R12). Which of the two
 * it is decides `hls-player.tsx`. A film that is not closed leaks a worker and goes on fetching pieces for a video
 * nobody watches, so each way ends with `close`.
 */
export type Film = { url: string; levels: readonly FilmLevel[] };

export type FilmStart = {
  quality: Quality;
  /** The place to go to. It is asked when the film can go there, because the visitor may have moved it meanwhile. */
  position: () => number;
  /** Nothing plays any more, after everything the player tries by itself. */
  onFailed: () => void;
};

export type OpenFilm = { choose: (quality: Quality) => void; close: () => void };

function empty(video: HTMLVideoElement): void {
  video.removeAttribute("src");
  video.load();
}

/** It must run inside the press itself: a phone refuses to start a film later. */
export function openNatively(video: HTMLVideoElement, film: Film, { quality, position }: FilmStart): OpenFilm {
  let address = "";
  const goToPlace = () => {
    video.currentTime = position();
  };
  const load = (chosen: Quality) => {
    address = appleAddress(film, chosen);
    video.src = address;
  };
  video.addEventListener("loadedmetadata", goToPlace);
  load(quality);
  return {
    choose(chosen) {
      if (appleAddress(film, chosen) === address) return;
      const playing = !video.paused;
      load(chosen);
      // A refusal and a failure are both told by the element itself.
      if (playing) video.play().catch(() => {});
    },
    close() {
      video.removeEventListener("loadedmetadata", goToPlace);
      empty(video);
    },
  };
}

/** hls.js comes over the line only now, after the press (FR-030). */
export function openWithHLS(video: HTMLVideoElement, film: Film, start: FilmStart, library: () => Promise<typeof Hls>): OpenFilm {
  let hls: Hls | null = null;
  let closed = false;
  let quality = start.quality;

  const followChoice = () => {
    // The next piece comes in the new size; what is loaded plays on, so nothing stops.
    if (hls) hls.nextLevel = hlsLevel(film, quality, hls.levels.map((level) => level.uri));
  };
  const close = () => {
    if (closed) return;
    closed = true;
    hls?.destroy();
    hls = null;
    empty(video);
  };
  const fail = () => {
    if (closed) return;
    close();
    start.onFailed();
  };

  library()
    .then((Library) => {
      if (closed) return;
      if (!Library.isSupported()) return fail();
      hls = new Library({ startPosition: start.position(), capLevelToPlayerSize: true });
      hls.on(Library.Events.MANIFEST_PARSED, followChoice);
      // hls.js reports errors all the time and repairs most of them; only a fatal one is the end.
      hls.on(Library.Events.ERROR, (_event, data) => {
        if (data.fatal) fail();
      });
      hls.loadSource(film.url);
      // The press asked for it already, but a source that comes in the same moment stops it. That happens with every film
      // after the first of a visit, when hls.js is at hand.
      const wanted = !video.paused;
      hls.attachMedia(video);
      if (wanted) video.play().catch(() => {});
    })
    .catch(fail);

  return {
    choose(chosen) {
      quality = chosen;
      followChoice();
    },
    close,
  };
}
