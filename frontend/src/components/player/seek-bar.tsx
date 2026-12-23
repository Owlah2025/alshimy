"use client";

import * as React from "react";
import { formatDuration } from "@/lib/formatters/size";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.player;

/**
 * The bar of the audio player (Lesson and LessonDesktop artboards; the drawing is `.seek-bar` in
 * `globals.css`). A native range input, so the keyboard and screen readers work; it runs from right to
 * left. The sound moves when the thumb is let go, not at every pixel of the way.
 */
export function SeekBar({
  position,
  duration,
  onSeek,
  className,
}: {
  position: number;
  duration: number | null;
  onSeek: (position: number) => void;
  className?: string;
}) {
  const input = React.useRef<HTMLInputElement>(null);
  const [dragged, setDragged] = React.useState<number | null>(null);
  const last = Math.max(1, Math.floor(duration ?? 0));
  const shown = Math.min(last, Math.floor(dragged ?? position));

  React.useEffect(() => {
    const bar = input.current;
    if (!bar) return;
    // React's `onChange` is the browser's `input`. The browser's own `change` comes once: when the
    // thumb is let go, and at each press of a key.
    const settle = () => {
      setDragged(null);
      onSeek(Number(bar.value));
    };
    bar.addEventListener("change", settle);
    return () => bar.removeEventListener("change", settle);
  }, [onSeek]);

  return (
    <input
      ref={input}
      type="range"
      dir="rtl"
      min={0}
      max={last}
      step={1}
      value={shown}
      disabled={duration === null}
      onChange={(event) => setDragged(Number(event.target.value))}
      aria-label={words.position}
      aria-valuetext={words.positionText(formatDuration(shown), formatDuration(duration ?? 0))}
      style={{ "--seek": shown / last } as React.CSSProperties}
      className={cn("seek-bar", className)}
    />
  );
}
