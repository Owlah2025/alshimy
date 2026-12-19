import * as React from "react";
import { cn } from "@/lib/utils";

/**
 * The place the sticky mini audio player takes (MiniPlayer artboard): a 64px navy bar with a 3px
 * progress line on its top edge. Spec 003 builds the player; here it is only the container, and it
 * stays hidden while nothing plays, so it takes no space and is read by no screen reader.
 *
 * Below 1024px it sits directly above the bottom navigation; on desktop it is the bottom player bar.
 */
export function PlayerSlot({ children }: { children?: React.ReactNode }) {
  const playing = React.Children.count(children) > 0;
  return (
    <div
      data-testid="player-slot"
      hidden={!playing}
      className={cn(
        "fixed inset-x-0 bottom-16 z-30 h-16 border-t-[3px] border-sh-gold-500 bg-sh-navy-900 text-sh-ivory lg:bottom-0",
        !playing && "hidden",
      )}
    >
      {children}
    </div>
  );
}
