"use client";

import * as React from "react";
import type { OpenFilm } from "@/components/media/film-source";
import { openFilm } from "@/components/media/hls-player";
import type { FilmLevel } from "@/lib/api/public-types";
import { listening } from "@/lib/player/listening-store";
import type { Quality } from "@/lib/player/quality-state";
import type { LessonTrack } from "./player-provider";
import { useMedia, type MediaPlayer, type MediaSource } from "./use-media";

/** A lesson with our own film. Its address is the list of all levels. */
export type FilmTrack = LessonTrack & { levels: FilmLevel[] };

export type FilmPlayer = MediaPlayer<FilmTrack, HTMLVideoElement> & {
  /** What this device chose; whether a film has it is asked of the film (`shownQuality`). */
  quality: Quality;
  choose: (quality: Quality) => void;
};

/** The one `<video>` of the page with a film of ours, by the rules of the sound (spec 005, research R12). */
export function useFilm(): FilmPlayer {
  const open = React.useRef<OpenFilm | null>(null);
  const chosen = React.useRef<Quality>("auto");
  const [quality, setQuality] = React.useState<Quality>("auto");
  React.useEffect(() => {
    chosen.current = listening.quality();
    setQuality(chosen.current);
  }, []);

  const source = React.useMemo<MediaSource<FilmTrack, HTMLVideoElement>>(() => {
    const close = () => {
      open.current?.close();
      open.current = null;
    };
    const begin: MediaSource<FilmTrack, HTMLVideoElement>["open"] = (element, track, position, onFailed) => {
      close();
      open.current = openFilm(element, track, { quality: chosen.current, position, onFailed });
    };
    return { open: begin, again: begin, close };
  }, []);

  const film = useMedia(source);
  return {
    ...film,
    quality,
    choose(next) {
      chosen.current = next;
      setQuality(next);
      listening.keepQuality(next);
      open.current?.choose(next);
    },
  };
}
