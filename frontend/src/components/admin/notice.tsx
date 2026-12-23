"use client";

import Link from "next/link";
import * as React from "react";
import { adminMessage, isEditConflict, seriesInTheWay } from "@/lib/admin/messages";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

export type NoticeValue = { ok: string } | { error: unknown } | null;

/**
 * The result of the last action: the green and red strips of the AdminSettings artboard. A record
 * someone else changed offers the one thing that helps, loading it again; a playlist that is already
 * on the site, the series that has it.
 */
export function Notice({ value, className }: { value: NoticeValue; className?: string }) {
  const failed = value !== null && "error" in value;
  const other = failed ? seriesInTheWay(value.error) : undefined;
  return (
    <div aria-live="polite" className={value ? className : undefined}>
      {value ? (
        <div
          role={failed ? "alert" : "status"}
          data-testid="notice"
          className={cn(
            "rounded-[10px] px-4 py-3 text-small font-medium",
            failed ? "bg-badge-youtube text-badge-youtube-foreground" : "bg-badge-completed text-badge-completed-foreground",
          )}
        >
          {failed ? adminMessage(value.error) : value.ok}
          {failed && isEditConflict(value.error) ? (
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="ms-2 inline-flex min-h-11 items-center font-semibold underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              {strings.content.reload}
            </button>
          ) : null}
          {other ? (
            <Link
              href={`/admin/series/${other}`}
              className="ms-2 inline-flex min-h-11 items-center font-semibold underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              {strings.playlist.openSeries}
            </Link>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
