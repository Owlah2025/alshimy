import { Container } from "@/components/layout/container";
import { SiteHeader } from "@/components/layout/site-header";
import { cn } from "@/lib/utils";

/**
 * The body of a public page: `#main`, where the skip link of the root layout jumps to, in the 1200px
 * container. The edges are the 16px of the phone artboards. The page puts its own mobile header
 * before it (`contracts/ui-routes.md` of spec 003, Headers). `lead` is a band over the whole width.
 */
export function PageMain({ lead, className, children }: { lead?: React.ReactNode; className?: string; children: React.ReactNode }) {
  return (
    <main id="main" tabIndex={-1} className="flex-1 focus:outline-none">
      {lead}
      <Container className={cn("px-4 pb-6 pt-3.5 lg:pb-12 lg:pt-8", className)}>{children}</Container>
    </main>
  );
}

/** A page under the site's own header (Main artboard), for the pages that have no header of their own yet. */
export function SitePage({ children }: { children: React.ReactNode }) {
  return (
    <>
      <SiteHeader />
      <PageMain className="px-5 py-8 lg:py-12">{children}</PageMain>
    </>
  );
}
