"use client";

import Link from "next/link";
import type { LiveStatus as Status } from "@/lib/api/admin-live";
import { since } from "@/lib/formatters/since";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { textButtonClass } from "./panel";
import { useNow } from "./use-now";

const copy = strings.liveScreen;

const dots = { live: "bg-sh-live", not_live: "bg-muted-foreground/60", unknown: "bg-sh-gold-500" };

/** What the site knows of the channel by itself, and how much was asked of YouTube today (Admin artboard, live tab). */
export function LiveStatus({ status: { detection, usage } }: { status: Status }) {
  const now = useNow(10_000);
  const channelLine = detection.connected
    ? detection.channel === null
      ? strings.settings.youTubeLine[detection.channel_problem ?? "waiting"]
      : null
    : strings.settings.youTubeLine.not_connected;
  const checked = detection.checked_at !== null && now !== null ? copy.checked(since(new Date(detection.checked_at), now)) : null;
  const problem = detection.problem === null ? null : (copy.problems[detection.problem as "quota"] ?? copy.problems.unavailable);

  return (
    <section
      aria-label={copy.detection}
      data-testid="live-detection"
      className="flex items-start gap-2.5 rounded-lg border border-border bg-card px-3.5 py-3"
    >
      <span aria-hidden className={cn("mt-2 size-2.5 shrink-0 rounded-full", dots[detection.state])} />
      <div className="min-w-0 flex-1">
        <div role="status">
          <h2 className="font-body text-[15px] font-semibold text-foreground">{copy.states[detection.state]}</h2>
          {detection.title === null ? null : <p className="break-words text-small">{detection.title}</p>}
        </div>
        {channelLine === null ? (
          <p className="text-xs leading-[1.7] text-muted-foreground">{[copy.every, checked].filter((part) => part !== null).join(" · ")}</p>
        ) : (
          <p className="text-[13px] leading-[1.7] text-muted-foreground">
            {channelLine}{" "}
            {detection.connected && detection.channel_problem !== null ? (
              <Link href="/admin/settings?tab=channels" className={cn(textButtonClass, "px-0 underline")}>
                {copy.openChannels}
              </Link>
            ) : null}
          </p>
        )}
        {problem === null || channelLine !== null ? null : <p className="mt-1 text-[13px] font-medium text-badge-youtube-foreground">{problem}</p>}
        <p data-testid="live-usage" className="text-xs leading-[1.7] text-muted-foreground">
          {copy.usage(usage.units, usage.limit)}
        </p>
      </div>
    </section>
  );
}
