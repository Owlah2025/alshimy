"use client";

import Hls from "hls.js";
import { useEffect, useRef, useState } from "react";
import { chooseHLSEngine, isAppleWebKit } from "./hls-engine";

/**
 * The one HLS attachment and teardown used by every surface that plays a lesson video.
 *
 * Lesson videos are public and unprotected (`BR-C6`): the manifest is served from the public
 * bucket, with no playback token, no watermark and no download blocking. What this component owns
 * is the part that is easy to get subtly wrong: a player that keeps a dead `Hls` instance attached
 * after a fatal error leaks a worker and a network loop, and one that leaves `src` set on unmount
 * keeps fetching segments for a video nobody is watching.
 */
export function HLSPlayer({
  manifestURL,
  label,
  unavailableLabel,
  testID,
  unavailableTestID,
  className,
  autoPlay = false,
}: {
  /** The public HLS manifest (`.m3u8`) of the video. */
  manifestURL: string;
  /** The accessible name for the video element. */
  label: string;
  /** What to say when the stream cannot be played. */
  unavailableLabel: string;
  testID: string;
  unavailableTestID: string;
  className?: string;
  autoPlay?: boolean;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [unavailable, setUnavailable] = useState(false);

  useEffect(() => {
    const video = videoRef.current;
    if (!video || !manifestURL) return;
    let hls: Hls | null = null;
    setUnavailable(false);

    const mediaFailed = () => setUnavailable(true);
    video.addEventListener("error", mediaFailed);

    const engine = chooseHLSEngine({
      hlsJS: Hls.isSupported(),
      nativeHLS: video.canPlayType("application/vnd.apple.mpegurl") !== "",
      appleWebKit: isAppleWebKit(navigator),
    });
    if (engine === "hls.js") {
      hls = new Hls();
      hls.on(Hls.Events.ERROR, (_event, data) => {
        // Only fatal errors surface. hls.js reports recoverable network and media
        // errors routinely and recovers from them itself; treating those as
        // failures would replace a stream that is about to resume with an error
        // message.
        if (data.fatal) setUnavailable(true);
      });
      hls.loadSource(manifestURL);
      hls.attachMedia(video);
    } else if (engine === "native") {
      // Apple WebKit plays HLS natively and has no hls.js instance to tear down.
      video.src = manifestURL;
    } else {
      setUnavailable(true);
    }

    return () => {
      video.removeEventListener("error", mediaFailed);
      hls?.destroy();
      video.removeAttribute("src");
      video.load();
    };
  }, [manifestURL]);

  if (unavailable) {
    return (
      <p
        role="alert"
        data-testid={unavailableTestID}
        className="text-sm text-destructive"
      >
        {unavailableLabel}
      </p>
    );
  }

  return (
    <video
      ref={videoRef}
      controls
      autoPlay={autoPlay}
      data-testid={testID}
      aria-label={label}
      className={className ?? "w-full rounded-lg bg-card"}
    />
  );
}
