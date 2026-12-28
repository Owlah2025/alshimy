import * as React from "react";

/** A thin progress bar (AdminContent artboard, the R2 box). */
export function ProgressBar({ fraction, label }: { fraction: number; label: string }) {
  const percent = Math.floor(fraction * 100);
  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={percent}
      className="h-1.5 w-full overflow-hidden rounded-pill bg-border"
    >
      <div className="h-full rounded-pill bg-primary" style={{ inlineSize: `${percent}%` }} />
    </div>
  );
}
