import * as React from "react";
import { cn } from "@/lib/utils";

/**
 * "This region is still loading", said once, in words.
 *
 * It announces itself to a screen reader, and its label is a required prop, so no text gets in
 * that is not in `strings.ts`.
 *
 * Pass `visuallyHidden` when a skeleton already carries the visual signal — the status still needs
 * to be announced, but it must not be drawn twice.
 */
export function LoadingState({
  label,
  visuallyHidden = false,
  className,
  testID,
}: {
  label: string;
  visuallyHidden?: boolean;
  className?: string;
  testID?: string;
}) {
  return (
    <p
      role="status"
      aria-live="polite"
      data-testid={testID}
      className={
        visuallyHidden ? "sr-only" : cn("py-6 text-sm text-muted-foreground", className)
      }
    >
      {label}
    </p>
  );
}

/**
 * A placeholder that holds the space its content will occupy.
 *
 * Reserving the height is the point: the alternative these screens used was rendering nothing until
 * the response arrived, so content appeared by pushing the rest of the page down.
 *
 * Decorative — `aria-hidden`. The announcement belongs to a `LoadingState` beside it.
 */
export function SkeletonBlock({
  className,
  rows = 3,
}: {
  className?: string;
  rows?: number;
}) {
  return (
    <div aria-hidden className={cn("space-y-3", className)}>
      {Array.from({ length: rows }, (_, index) => (
        <div key={index} className="h-16 animate-pulse rounded-lg bg-muted" />
      ))}
    </div>
  );
}
