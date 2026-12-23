"use client";

import * as React from "react";

/**
 * The time, moved on every `everyMS`. Null on the server and until the page is ready, because the
 * server's «من 12 دقيقة» would not be the browser's.
 */
export function useNow(everyMS: number): Date | null {
  const [now, setNow] = React.useState<Date | null>(null);
  React.useEffect(() => {
    setNow(new Date());
    const timer = window.setInterval(() => setNow(new Date()), everyMS);
    return () => window.clearInterval(timer);
  }, [everyMS]);
  return now;
}
