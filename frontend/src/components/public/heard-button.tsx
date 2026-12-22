"use client";

import { CircleCheck } from "lucide-react";
import { usePlayer } from "@/components/player/player-provider";
import { useListening } from "@/components/player/use-listening";
import { lessonAction } from "@/components/public/lesson-action";
import { listening } from "@/lib/player/listening-store";
import { isRunning } from "@/lib/player/machine";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.lesson;

/**
 * «علّم كمسموع» and its taking back (Lesson artboard; FR-022), for everyone, on this device. A lesson marked while it
 * is paused in the player leaves the player too: there is nothing to go on with.
 */
export function HeardButton({ id, seriesID, duration }: { id: string; seriesID: string | null; duration: number | null }) {
  const { state, close } = usePlayer();
  const heard = useListening()[id]?.done ?? false;
  return (
    <button
      type="button"
      aria-pressed={heard}
      onClick={() => {
        if (!heard && state.track?.id === id && !isRunning(state)) close();
        listening.mark({ id, seriesID }, !heard, duration);
      }}
      className={cn(
        lessonAction,
        "no-js:hidden",
        heard && "border-badge-completed-foreground/40 bg-badge-completed text-badge-completed-foreground hover:border-badge-completed-foreground lg:border-badge-completed-foreground/40 lg:hover:bg-badge-completed",
      )}
    >
      <CircleCheck strokeWidth={1.75} aria-hidden />
      {heard ? words.heard : words.markHeard}
    </button>
  );
}
