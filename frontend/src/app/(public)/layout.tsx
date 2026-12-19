import { BottomNav } from "@/components/layout/bottom-nav";
import { Container } from "@/components/layout/container";
import { DesktopHeader } from "@/components/layout/desktop-header";
import { PlayerSlot } from "@/components/layout/player-slot";
import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";

/**
 * The public layout (`contracts/ui-routes.md`). Below 1024px: the Main artboard's header, the page,
 * the footer, the player slot and the bottom navigation. At 1024px and wider: the HomeDesktop
 * artboard's header, the page in the 1200px container, the three-column footer and the bottom player
 * slot, with no bottom navigation. The skip link in the root layout jumps to `#main`.
 */
export default function PublicLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col bg-background pb-16 lg:pb-0">
      <SiteHeader />
      <DesktopHeader />
      <main id="main" tabIndex={-1} className="flex-1 py-8 focus:outline-none lg:py-12">
        <Container>{children}</Container>
      </main>
      <SiteFooter />
      <PlayerSlot />
      <BottomNav />
    </div>
  );
}
