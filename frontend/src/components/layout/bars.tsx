"use client";

import * as React from "react";
import { usePathname } from "next/navigation";
import { isExamAttempt } from "./navigation";

/** Whether the attempt on this page is over, so that nothing is lost by a wrong tap any more. */
let over = false;
const listeners = new Set<() => void>();

function tell(now: boolean) {
  over = now;
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

/**
 * Whether the bars at the bottom of the screen and the footer are there. While an attempt opens and runs they are not: a wrong tap
 * costs time (D14 of spec 007). A lesson that plays goes on, only without its player: it is an exam at home.
 */
export function useBars(): boolean {
  const pathname = usePathname() ?? "/";
  const isOver = React.useSyncExternalStore(subscribe, () => over, () => false);
  return !isExamAttempt(pathname) || isOver;
}

/** The result of an attempt wears this, and has the bars again, as drawn. */
export function useBarsAgain(): void {
  React.useEffect(() => {
    tell(true);
    return () => tell(false);
  }, []);
}

export function WithBars({ children }: { children: React.ReactNode }) {
  return useBars() ? children : null;
}
