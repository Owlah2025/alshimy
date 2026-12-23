"use client";

/** Facebook's own player, whose address our API builds. Anything else is not put into a frame. */
const PLAYER = "https://www.facebook.com/plugins/video.php?";

const takeFocus = (frame: HTMLIFrameElement | null) => frame?.focus();

/**
 * Facebook's player for one video (spec 004, research R11). It is put on the page after a press, so nothing is
 * asked of Facebook before, and no script of Facebook runs in our page.
 */
export function FacebookFrame({ url, title }: { url: string; title: string }) {
  if (!url.startsWith(PLAYER)) return null;
  return (
    <iframe
      ref={takeFocus}
      src={url}
      title={title}
      allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
      referrerPolicy="strict-origin-when-cross-origin"
      className="size-full border-0"
    />
  );
}
