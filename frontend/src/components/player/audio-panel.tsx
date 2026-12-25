"use client";

import * as React from "react";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { NextOffer, PlayerControls, PlayerFailure } from "./player-controls";
import type { MediaPlayer } from "./use-media";

type Offer = { title: string; onPlay: () => void };

const words = strings.public.player;

const never = () => () => {};
/** False in the HTML the server sent, true once the page is alive. */
function useHydrated(): boolean {
  return React.useSyncExternalStore(never, () => true, () => false);
}

/**
 * The large audio player of a lesson (Lesson and LessonDesktop artboards). Until the page is alive, and
 * without JavaScript, the browser's own control is in its place, in a box of the same height (FR-033).
 *
 * A lesson that this device left in the middle says from where it goes on, with a way back to its start
 * (D5). At the end of a lesson the next one is offered, and does not start by itself (FR-024).
 */
export function AudioPanel({
  audio,
  url,
  next,
  className,
}: {
  audio: Pick<MediaPlayer, "state" | "seek" | "skip" | "toggle" | "setSpeed" | "retry">;
  url: string;
  next: Offer | null;
  className?: string;
}) {
  const hydrated = useHydrated();
  return (
    <div
      className={cn("bg-pattern rounded-lg px-4 py-5 text-sh-ivory lg:rounded-[16px] lg:px-10 lg:py-9", className)}
      data-testid="audio-panel"
    >
      <div className="flex min-h-[152px] flex-col justify-center lg:min-h-32">
        {hydrated ? (
          <PlayerControls player={audio} resumeFrom={audio.state.resumeFrom} testID="audio" />
        ) : (
          <audio controls preload="metadata" src={url} className="w-full" />
        )}
      </div>
      <PlayerFailure player={audio} text={words.error} />
      <NextOffer next={next && { ...next, label: words.playNext }} />
    </div>
  );
}
