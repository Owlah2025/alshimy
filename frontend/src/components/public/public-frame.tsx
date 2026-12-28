import { WithBars } from "@/components/layout/bars";
import { BottomNav, BottomNavSpace } from "@/components/layout/bottom-nav";
import { DesktopHeader } from "@/components/layout/desktop-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { MiniPlayer, MiniPlayerSpace } from "@/components/player/mini-player";
import { PlayerProvider } from "@/components/player/player-provider";

/**
 * What every public page stands in (`contracts/ui-routes.md`). Below 1024px: the page with its own
 * header, the footer, and at the bottom of the screen the small player above the navigation. At 1024px and wider:
 * the HomeDesktop artboard's header, the page, the three-column footer and the small player, with no bottom
 * navigation. The sound lives here too, so it goes on from page to page (FR-019). The public layout wears it, and
 * so does the page for an address that does not exist.
 */
export function PublicFrame({ children }: { children: React.ReactNode }) {
  return (
    <PlayerProvider>
      <div className="flex min-h-dvh flex-col bg-background">
        <DesktopHeader />
        {children}
        <WithBars>
          <SiteFooter />
        </WithBars>
        <MiniPlayerSpace />
        <BottomNavSpace />
        <div className="fixed inset-x-0 bottom-0 z-40">
          <MiniPlayer />
          <BottomNav />
        </div>
      </div>
    </PlayerProvider>
  );
}
