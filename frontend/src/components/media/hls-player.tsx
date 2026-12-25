"use client";

import { useEffect, useRef, useState } from "react";
import { openNatively, openWithHLS, type Film, type FilmStart, type OpenFilm } from "./film-source";
import { chooseHLSEngine, isAppleWebKit, type HLSEngine } from "./hls-engine";

/**
 * The one way into a `<video>` for every surface that plays a film of ours: the lesson page with the controls of the
 * site (`components/player/video-panel.tsx`) and the panel of the admins with the browser's own.
 *
 * The films are public (`BR-C6`): their lists lie in the public storage for anybody, and nothing protects a film or
 * stops a download. hls.js is asked for after the press and only where it is needed (FR-030), so everything here
 * works before it is there.
 */

/** What hls.js asks of a browser (`Hls.isSupported()`), without hls.js. */
function takesPieces(): boolean {
  const { ManagedMediaSource, MediaSource } = globalThis as { ManagedMediaSource?: typeof globalThis.MediaSource; MediaSource?: typeof globalThis.MediaSource };
  const source = ManagedMediaSource ?? MediaSource;
  return source?.isTypeSupported('video/mp4; codecs="avc1.42E01E,mp4a.40.2"') ?? false;
}

/** What plays a film here; "none" where nothing does. */
export function filmEngine(video: HTMLVideoElement): HLSEngine {
  return chooseHLSEngine({
    hlsJS: takesPieces(),
    nativeHLS: video.canPlayType("application/vnd.apple.mpegurl") !== "",
    appleWebKit: isAppleWebKit(navigator),
  });
}

const library = () => import("hls.js/light").then((module) => module.default);

/** Opens a film. Inside a press, or a phone does not let it start. */
export function openFilm(video: HTMLVideoElement, film: Film, start: FilmStart): OpenFilm {
  return filmEngine(video) === "native" ? openNatively(video, film, start) : openWithHLS(video, film, start, library);
}

/** A film with the browser's own buttons, which plays as soon as it is on the page and remembers nothing. */
export function HLSPlayer({
  url,
  label,
  unavailableLabel,
  className,
}: {
  url: string;
  /** The accessible name for the video element. */
  label: string;
  /** What to say when the film cannot be played. */
  unavailableLabel: string;
  className?: string;
}) {
  const ref = useRef<HTMLVideoElement>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const video = ref.current;
    if (!video) return;
    setFailed(false);
    if (filmEngine(video) === "none") return setFailed(true);
    const open = openFilm(video, { url, levels: [] }, { quality: "auto", position: () => 0, onFailed: () => setFailed(true) });
    video.play().catch(() => {});
    // The button that brought it here is gone.
    video.focus({ preventScroll: true });
    return open.close;
  }, [url]);

  return (
    <>
      <video
        ref={ref}
        controls
        playsInline
        onError={() => setFailed(true)}
        data-testid="film"
        aria-label={label}
        className={failed ? "hidden" : (className ?? "aspect-video w-full rounded-lg bg-sh-navy-950")}
      />
      {failed ? (
        <p role="alert" className="text-[13px] font-medium text-destructive">
          {unavailableLabel}
        </p>
      ) : null}
    </>
  );
}
