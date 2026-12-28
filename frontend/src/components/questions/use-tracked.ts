"use client";

import * as React from "react";
import { readTracked, type Tracked } from "@/lib/api/questions";
import { humanCheckOnBoard } from "@/lib/identity/human-check";
import { isTrackToken } from "@/lib/questions/track";

/** After «اربط تليجرام»: how often, and for how long, the page asks whether Start was pressed (D6). */
const ASK_EVERY_MS = 5_000;
const ASK_FOR_MS = 120_000;

export type Found = Tracked | "unknown" | "failed" | "loading";

/**
 * Whether the page was really loaded, with its own headers and without Cloudflare's script (research R4). The browser's
 * "back" can lead here from another page of the site without a load, and then neither is true.
 */
function loadedForItself(): boolean {
  const [load] = performance.getEntriesByType("navigation");
  return !humanCheckOnBoard() && (!load || new URL(load.name).pathname.startsWith("/ask/track/"));
}

/** The question of a private link: asked for once, again when the page is seen again, and after «اربط تليجرام». */
export function useTracked(token: string | undefined): { found: Found; retry: () => void; watch: () => void } {
  const [found, setFound] = React.useState<Found>("loading");
  const [watchUntil, setWatchUntil] = React.useState<number | null>(null);

  const read = React.useCallback(async () => {
    const answer = isTrackToken(token) ? await readTracked(token) : "unknown";
    // Without an answer, what is on the page stays.
    setFound((before) => answer ?? (typeof before === "string" ? "failed" : before));
  }, [token]);

  React.useEffect(() => {
    if (!loadedForItself()) {
      window.location.reload();
      return;
    }
    void read();
    const seen = () => document.visibilityState === "visible" && void read();
    document.addEventListener("visibilitychange", seen);
    return () => document.removeEventListener("visibilitychange", seen);
  }, [read]);

  const linked = typeof found !== "string" && found.telegram?.linked === true;
  React.useEffect(() => {
    if (watchUntil === null || linked) return;
    const timer = setInterval(() => {
      if (Date.now() > watchUntil) setWatchUntil(null);
      else if (document.visibilityState === "visible") void read();
    }, ASK_EVERY_MS);
    return () => clearInterval(timer);
  }, [watchUntil, linked, read]);

  return {
    found,
    retry() {
      setFound("loading");
      void read();
    },
    watch: () => setWatchUntil(Date.now() + ASK_FOR_MS),
  };
}
