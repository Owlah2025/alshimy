"use client";

import * as React from "react";
import { createCountdown } from "@/lib/exams/countdown";
import { clock } from "@/lib/identity/email-code";
import { strings } from "@/lib/strings";

/** The time that an attempt has left, beside its line in «حسابي». The page of the attempt asks the server, this one only counts. */
export function RunningTime({ remaining }: { remaining: number }) {
  const [seconds, setSeconds] = React.useState(Math.ceil(remaining / 1000));
  React.useEffect(() => {
    const countdown = createCountdown();
    countdown.told(remaining, countdown.now());
    const look = () => setSeconds(Math.ceil((countdown.left() ?? 0) / 1000));
    const timer = setInterval(look, 1000);
    return () => clearInterval(timer);
  }, [remaining]);
  return <span className="text-[13px] font-normal tabular-nums text-muted-foreground">{strings.attempt.mine.left(clock(seconds))}</span>;
}
