/**
 * Which engine plays an application-issued HLS manifest in this browser.
 *
 * Apple WebKit — Safari on macOS, and every browser on iPadOS and iOS — plays HLS natively through
 * AVFoundation, and that is the engine it is used with. hls.js 1.5+ also reports itself supported
 * there, through ManagedMediaSource, and choosing it first is what left iPad and iPhone Students on
 * a permanent buffering spinner with seeking that never landed: the OS pauses and evicts a
 * ManagedMediaSource buffer on its own schedule, and the element never recovered from it. The
 * native engine owns its own buffering and seeking on those devices, so it is preferred wherever it
 * exists on Apple WebKit.
 *
 * Everywhere else hls.js stays first. Some non-Apple browsers now answer `canPlayType` for HLS as
 * well, and switching them on that answer alone would trade a proven engine for an untested one.
 */
export type HLSEngine = "native" | "hls.js" | "none";

export type HLSEngineSupport = {
  /** `Hls.isSupported()`. */
  hlsJS: boolean;
  /** `video.canPlayType("application/vnd.apple.mpegurl") !== ""`. */
  nativeHLS: boolean;
  /** Whether the page is rendered by Apple WebKit. */
  appleWebKit: boolean;
};

export function chooseHLSEngine(support: HLSEngineSupport): HLSEngine {
  if (support.appleWebKit && support.nativeHLS) return "native";
  if (support.hlsJS) return "hls.js";
  if (support.nativeHLS) return "native";
  return "none";
}

/**
 * Apple WebKit, by the engine vendor rather than the user agent.
 *
 * iPadOS Safari presents a desktop macOS user agent, so a user-agent test misses exactly the device
 * this exists for. `navigator.vendor` is "Apple Computer, Inc." for every WebKit browser on Apple
 * platforms, including Chrome and Firefox on iOS and iPadOS, and for nothing else.
 */
export function isAppleWebKit(navigatorLike: { vendor?: string } | null | undefined): boolean {
  return navigatorLike?.vendor === "Apple Computer, Inc.";
}
