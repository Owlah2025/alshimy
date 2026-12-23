import * as React from "react";

/**
 * The bar of the small audio player (MiniPlayer artboard): 64px of navy above the bottom navigation, and
 * from 1024px the bar at the bottom of the page (HomeDesktop artboard), as wide as the page's content.
 * It exists only while the player shows something, so it takes no space and no screen reader reads it.
 */
export function PlayerSlot({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <section
      aria-label={label}
      data-bar="player"
      data-testid="player-slot"
      className="relative bg-sh-navy-900 text-sh-ivory lg:border-t-[3px] lg:border-on-navy-border"
    >
      <div className="flex min-h-16 items-center gap-2.5 px-3 py-1 lg:mx-auto lg:min-h-[68px] lg:max-w-container lg:gap-3.5 lg:px-6">{children}</div>
    </section>
  );
}
