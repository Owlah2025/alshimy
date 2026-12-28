"use client";

import * as React from "react";
import { Clock, TriangleAlert } from "lucide-react";
import { minuteToSay } from "@/lib/exams/countdown";
import { clock } from "@/lib/identity/email-code";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.attempt.time;

/**
 * The time of an attempt (Exam artboard; D13). Read aloud at ten, five and one minutes, and not each second. In the last minute
 * the sign changes with the colour.
 */
export function TimeLeft({ seconds }: { seconds: number }) {
  const before = React.useRef(seconds);
  const [said, setSaid] = React.useState("");
  React.useEffect(() => {
    const minutes = minuteToSay(before.current * 1000, seconds * 1000);
    before.current = seconds;
    if (minutes !== null) setSaid(words.say(minutes));
  }, [seconds]);
  const last = seconds <= 60;
  const Sign = last ? TriangleAlert : Clock;
  return (
    <div className="shrink-0">
      <span
        role="timer"
        aria-label={words.left}
        data-last={last ? "true" : undefined}
        className={cn(
          "me-2 flex h-[34px] items-center gap-1.5 rounded-pill px-3 text-sm font-semibold tabular-nums",
          last ? "bg-badge-youtube text-badge-youtube-foreground" : "bg-badge-ongoing text-badge-ongoing-foreground",
        )}
      >
        <Sign className="size-4 shrink-0" strokeWidth={2} aria-hidden />
        {clock(seconds)}
      </span>
      <span role="status" className="sr-only">
        {said}
      </span>
    </div>
  );
}
