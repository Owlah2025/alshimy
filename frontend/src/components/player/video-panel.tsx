"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Maximize } from "lucide-react";
import { filmEngine } from "@/components/media/hls-player";
import { readNextPage } from "@/lib/api/playback";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { NextOffer, PlayerControls, PlayerFailure } from "./player-controls";
import { usePlayer } from "./player-provider";
import { pill, QualityMenu } from "./quality-menu";
import type { FilmTrack } from "./use-film";
import { VideoPoster } from "./video-poster";

const words = strings.public.player;

/** How long «هنكمّل من …» stays once the film goes on. */
const RESUME_SECONDS = 15;

/** An iPhone has no full screen for a page, only Apple's own for a film. */
type AppleVideo = HTMLVideoElement & { webkitEnterFullscreen?: () => void };

function openFullScreen(video: AppleVideo) {
  if (document.fullscreenElement) return void document.exitFullscreen();
  // Neither works before the film is there; the next press does.
  if (video.requestFullscreen) return void video.requestFullscreen().catch(() => {});
  try {
    video.webkitEnterFullscreen?.();
  } catch {
    // As above.
  }
}

const hasFullScreen = () => document.fullscreenEnabled || "webkitEnterFullscreen" in HTMLVideoElement.prototype;

/** The page of the next lesson once this film is over. */
function useNextPage(film: FilmTrack, ended: boolean) {
  const [next, setNext] = React.useState<{ title: string; href: string } | null>(null);
  React.useEffect(() => {
    if (!ended) return;
    let left = false;
    void readNextPage(film).then((page) => {
      if (!left) setNext(page);
    });
    return () => {
      left = true;
      setNext(null);
    };
  }, [film, ended]);
  return next;
}

/**
 * A lesson with our own film (spec 005, D1–D6): the panel of today before the press, and after it the picture with
 * the controls of the sound under it, so that nothing covers the sheikh. Before the press no part of the film and
 * nothing that plays it is loaded (FR-030). On an iPhone the film plays inside the page.
 */
export function VideoPanel({ film: track, hasSound }: { film: FilmTrack; hasSound: boolean }) {
  const { film } = usePlayer();
  const { state, close } = film;
  const router = useRouter();
  const video = React.useRef<HTMLVideoElement | null>(null);
  const [cannot, setCannot] = React.useState(false);
  const [resumed, setResumed] = React.useState<number | null>(null);
  const open = state.track?.id === track.id;
  const next = useNextPage(track, open && state.status === "ended");
  const { ref: attach, ...events } = film.element;

  // Leaving the page or the tab lets go of the film; its place stays remembered.
  React.useEffect(() => close, [close]);
  // In full screen the browser's own buttons are there, and only there.
  React.useEffect(() => {
    const change = () => {
      if (video.current) video.current.controls = document.fullscreenElement === video.current;
    };
    document.addEventListener("fullscreenchange", change);
    return () => document.removeEventListener("fullscreenchange", change);
  }, []);

  const start = () => {
    if (!video.current || filmEngine(video.current) === "none") return setCannot(true);
    setResumed(film.start(track) || null);
  };
  const seek = (position: number) => {
    setResumed(null);
    film.seek(position);
  };
  const skip = (direction: 1 | -1) => {
    setResumed(null);
    film.skip(direction);
  };
  const keys = (event: React.KeyboardEvent) => {
    if (event.ctrlKey || event.altKey || event.metaKey) return;
    const on = event.target as HTMLElement;
    // A button takes the space itself, and the bar takes the arrows. In a page from right to left the bar grows to the left.
    if (event.key === " " && !on.closest("button")) film.toggle();
    else if (event.key === "ArrowLeft" && !on.closest("input")) skip(1);
    else if (event.key === "ArrowRight" && !on.closest("input")) skip(-1);
    else if (event.code === "KeyF" && video.current) openFullScreen(video.current);
    else return;
    event.preventDefault();
  };

  if (cannot) {
    return (
      <p role="alert" className="rounded-lg border border-border bg-card p-4 text-foreground" data-testid="video-panel">
        {words.cannotPlay} {hasSound ? words.cannotPlaySound : null}
      </p>
    );
  }
  return (
    <div data-testid="video-panel" onKeyDown={open ? keys : undefined}>
      <div
        className={cn(
          "relative aspect-video overflow-hidden bg-sh-navy-950 text-xs text-on-navy-muted lg:text-caption",
          open ? "rounded-t-lg lg:rounded-t-[16px]" : "rounded-lg dark:border dark:border-border lg:rounded-[16px] no-js:hidden",
        )}
      >
        {/* It is here before the press, empty: an iPhone starts a film only in an element that the press can reach. */}
        <video
          {...events}
          ref={(element) => {
            video.current = element;
            attach(element);
          }}
          playsInline
          preload="none"
          aria-label={track.title}
          onClick={(event) => !event.currentTarget.controls && film.toggle()}
          className={cn("size-full", !open && "hidden")}
        />
        {open ? null : <VideoPoster caption={words.site} duration={track.duration} onStart={start} />}
      </div>
      {open ? (
        <div className="bg-pattern rounded-b-lg px-4 py-5 text-sh-ivory lg:rounded-b-[16px] lg:px-10 lg:py-7">
          <PlayerControls
            player={{ ...film, seek, skip }}
            resumeFrom={resumed !== null && state.position < resumed + RESUME_SECONDS ? resumed : null}
            testID="video"
            waiting={words.waiting}
            takesFocus
          >
            <QualityMenu levels={track.levels} chosen={film.quality} onChoose={film.choose} />
            {hasFullScreen() ? (
              <button type="button" onClick={() => video.current && openFullScreen(video.current)} className={pill}>
                <Maximize className="size-4" strokeWidth={2} aria-hidden />
                <span className="sr-only lg:not-sr-only">{words.fullScreen}</span>
              </button>
            ) : null}
          </PlayerControls>
          <PlayerFailure player={film} text={words.filmError} />
          <NextOffer next={next && { title: next.title, label: words.openNext, onPlay: () => router.push(next.href) }} />
          {hasSound ? <p className="mt-3 text-center text-xs text-on-navy-muted lg:hidden">{words.lockHint}</p> : null}
        </div>
      ) : null}
      {hasSound ? null : (
        <noscript>
          <p className="rounded-lg border border-border bg-card p-4 text-muted-foreground">{words.needsScript}</p>
        </noscript>
      )}
    </div>
  );
}
