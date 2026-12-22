"use client";

import { Check } from "lucide-react";
import { useListening } from "@/components/player/use-listening";
import { isStarted } from "@/lib/player/listening-store";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The number of a lesson in its circle (SeriesDetail artboard 32px, LessonDesktop artboard 28px): a tick once this
 * device heard the lesson, gold while it is begun or is the open one (FR-022).
 */
export function LessonDot({ id, number, current = false, small = false }: { id: string; number: number; current?: boolean; small?: boolean }) {
  const lesson = useListening()[id];
  const state = lesson?.done ? "heard" : isStarted(lesson) ? "started" : null;
  return (
    <span
      className={cn(
        "flex shrink-0 items-center justify-center rounded-full border-[1.5px] font-semibold",
        small ? "size-7 text-xs" : "size-8 text-caption",
        state === "heard"
          ? "border-primary bg-primary text-primary-foreground"
          : current || state === "started"
            ? "border-sh-gold-500 bg-badge-ongoing text-badge-ongoing-foreground"
            : "border-input bg-card text-muted-foreground",
      )}
    >
      {state === "heard" ? <Check className={small ? "size-3.5" : "size-4"} strokeWidth={2.5} aria-hidden /> : number}
      {state ? <span className="sr-only">{strings.public.lesson.states[state]}</span> : null}
    </span>
  );
}
