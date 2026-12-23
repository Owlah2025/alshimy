"use client";

import * as React from "react";
import { usePlayer } from "@/components/player/player-provider";
import { useSite } from "@/components/site-provider";
import { readLive } from "@/lib/api/live";
import type { LiveStream } from "@/lib/api/public-types";
import { pollWhileVisible } from "@/lib/live/poll";
import { isRunning } from "@/lib/player/machine";
import { strings } from "@/lib/strings";
import { LiveHero } from "./live-hero";

const words = strings.public.live;

/** How often an open page asks whether he is live (FR-026). */
const EVERY_MS = 30_000;

/**
 * What this tab knows, on any page it has shown. «رجوع» shows a page as it was rendered, with a clock and a
 * stream that have grown old in the meantime.
 */
const known = {
  /** How far the server's clock is ahead of this device's, once a page or an answer has told it. */
  aheadMS: null as number | null,
  /** When this tab last heard who is live. */
  heardAt: 0,
};

/**
 * The top of the front page: the live stream while there is one, else what the page was rendered with
 * (`BR-L1`; spec 004, research R9). It changes without a reload. A stream that the visitor started stays until
 * they leave the page or play a lesson, also when it is over or nobody can say.
 */
export function HeroSwitch({
  live,
  renderedAt,
  children,
}: {
  live: LiveStream | null;
  /**
   * The server's clock, in milliseconds: «بدأ منذ …» is the same on both sides, and right on a device that is not.
   * Null without a stream: nothing needs it then, and the page stays the same for everyone (spec 003, FR-039).
   */
  renderedAt: number | null;
  children: React.ReactNode;
}) {
  const { sheikhShortName: sheikh } = useSite();
  const player = usePlayer();
  const soundRuns = isRunning(player.state);
  const [stream, setStream] = React.useState(live);
  const [started, setStarted] = React.useState<LiveStream | null>(null);
  const [nowMS, setNowMS] = React.useState(renderedAt ?? 0);
  const [news, setNews] = React.useState("");
  const area = React.useRef<HTMLDivElement>(null);
  const hadFocus = React.useRef(false);

  // One thing plays at a time (FR-025): a lesson that starts closes the stream.
  React.useEffect(() => {
    if (soundRuns) setStarted(null);
  }, [soundRuns]);

  React.useEffect(() => {
    if (renderedAt !== null) known.aheadMS ??= renderedAt - Date.now();
    known.heardAt ||= Date.now();
    const tell = () => setNowMS(Date.now() + (known.aheadMS ?? 0));
    tell();
    const tick = window.setInterval(tell, EVERY_MS);
    return () => window.clearInterval(tick);
  }, [renderedAt]);

  const shownID = stream?.id;
  React.useEffect(
    () =>
      pollWhileVisible(EVERY_MS, Math.max(0, known.heardAt + EVERY_MS - Date.now()), readLive, ({ stream: next, serverMS }) => {
        known.heardAt = Date.now();
        known.aheadMS ??= serverMS - known.heardAt;
        setNowMS(known.heardAt + known.aheadMS);
        hadFocus.current = area.current?.contains(document.activeElement) ?? false;
        if (next?.id !== shownID) setNews(next ? words.badge(sheikh) : words.over);
        setStream(next);
      }),
    [shownID, sheikh],
  );

  // The numbers of the stream that plays go on; another stream does not take its place.
  const shown = started === null ? stream : stream?.id === started.id ? stream : started;
  const key = shown?.id ?? "";
  const before = React.useRef(key);
  React.useLayoutEffect(() => {
    if (before.current === key) return;
    before.current = key;
    if (!hadFocus.current) return;
    // What had the focus is gone with the old hero.
    const title = area.current?.querySelector("h1");
    title?.setAttribute("tabindex", "-1");
    title?.focus({ preventScroll: true });
  }, [key]);

  return (
    <div ref={area}>
      <p role="status" className="sr-only">
        {news}
      </p>
      {shown ? (
        <LiveHero
          key={key}
          stream={shown}
          over={stream?.id !== shown.id}
          started={started !== null}
          sheikh={sheikh}
          nowMS={nowMS}
          onStart={() => {
            player.pause();
            setStarted(shown);
          }}
        />
      ) : (
        children
      )}
    </div>
  );
}
