import { BottomNav, BottomNavSpace } from "@/components/layout/bottom-nav";
import { DesktopHeader } from "@/components/layout/desktop-header";
import { PlayerSlot } from "@/components/layout/player-slot";
import { SiteFooter } from "@/components/layout/site-footer";
import { PlayerProvider } from "@/components/player/player-provider";

/**
 * What every public page stands in (`contracts/ui-routes.md`). Below 1024px: the page with its own
 * header, the footer, the player slot and the bottom navigation. At 1024px and wider: the HomeDesktop
 * artboard's header, the page, the three-column footer and the bottom player slot, with no bottom
 * navigation. The sound lives here too, so it goes on from page to page (FR-019). The public layout wears it, and so does the page for an address that does not exist.
 */
export function PublicFrame({ children }: { children: React.ReactNode }) {
  return (
    <PlayerProvider>
      <div className="flex min-h-dvh flex-col bg-background">
        <DesktopHeader />
        {children}
        <SiteFooter />
        <BottomNavSpace />
        <PlayerSlot />
        <BottomNav />
      </div>
    </PlayerProvider>
  );
}
