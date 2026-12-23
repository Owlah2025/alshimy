"use client";

import { ExternalLink } from "lucide-react";
import { formatDuration } from "@/lib/formatters/size";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { PlayIcon } from "./icons";

const words = strings.public.player;

/** The button that had the focus is gone once the player is there, so the player takes it. */
const takeFocus = (frame: HTMLIFrameElement | null) => frame?.focus();

/** What YouTube calls a video. Anything else is not put into an address. */
const VIDEO_ID = /^[A-Za-z0-9_-]{11}$/;

/**
 * YouTube's own player, in its privacy-enhanced form (`BR-C5`). It is put on the page after a press and never
 * before; nothing may cover it (YouTube's rules).
 */
export function YouTubePlayer({ id, title }: { id: string; title: string }) {
  if (!VIDEO_ID.test(id)) return null;
  return (
    <iframe
      ref={takeFocus}
      src={`https://www.youtube-nocookie.com/embed/${id}?autoplay=1&playsinline=1&rel=0&hl=ar`}
      title={title}
      allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
      referrerPolicy="strict-origin-when-cross-origin"
      className="size-full border-0"
    />
  );
}

/**
 * A YouTube lesson (Lesson and LessonDesktop artboards; research R9): the drawn panel, and only after the
 * press the player. Nothing is asked of YouTube before.
 * The link under it is always there, for the day the player does not work.
 */
export function YouTubeFrame({
  id,
  title,
  duration,
  started,
  onStart,
}: {
  id: string;
  title: string;
  duration: number | null;
  started: boolean;
  onStart: () => void;
}) {
  if (!VIDEO_ID.test(id)) return null;
  return (
    <div data-testid="video-panel">
      <div
        className={cn(
          "relative aspect-video overflow-hidden rounded-lg bg-sh-navy-950 text-xs text-on-navy-muted dark:border dark:border-border lg:rounded-[16px] lg:text-caption",
          !started && "no-js:hidden",
        )}
      >
        {started ? (
          <YouTubePlayer id={id} title={title} />
        ) : (
          <>
            <button
              type="button"
              onClick={onStart}
              aria-label={words.playVideo}
              className="absolute inset-0 flex size-full items-center justify-center rounded-[inherit] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-sh-gold-300"
            >
              <span className="flex size-16 items-center justify-center rounded-full bg-sh-gold-500 text-sh-navy-900 lg:size-[84px] lg:[&_svg]:size-[34px]">
                <PlayIcon size={26} />
              </span>
            </button>
            <span className="pointer-events-none absolute bottom-2.5 start-3 lg:bottom-3.5 lg:start-4">{words.youtube}</span>
            {duration === null ? null : (
              <span className="pointer-events-none absolute bottom-2.5 end-3 lg:bottom-3.5 lg:end-4">{formatDuration(duration)}</span>
            )}
          </>
        )}
      </div>
      <a
        href={`https://www.youtube.com/watch?v=${id}`}
        target="_blank"
        rel="noopener"
        className="inline-flex h-11 items-center gap-1.5 rounded-md text-sm font-medium text-primary hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        {words.openYouTube}
        <ExternalLink className="size-4" strokeWidth={1.75} aria-hidden />
      </a>
    </div>
  );
}
