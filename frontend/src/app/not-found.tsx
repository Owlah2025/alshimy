import type { Metadata } from "next";
import { NotFoundCard, NotFoundContent } from "@/components/public/not-found-content";
import { PublicFrame } from "@/components/public/public-frame";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.notFound.title };

/** On request, as the public pages: made at build time, it would show the settings of a site that has none yet. */
export const dynamic = "force-dynamic";

/**
 * For an address that no page has. Next.js has one such page for the whole site, so a wrong address
 * under `/admin` shows it too (D16 of spec 003).
 *
 * Next.js also makes this file for every page that exists, and sends it along in case the page calls
 * `notFound()` where no nearer file answers. The site around it would then go with every page of the
 * panel, with the code of its player and its headers. Only the page itself is given `params`, so
 * everything else gets the card alone.
 */
export default function NotFound({ params }: { params?: Promise<unknown> }) {
  if (!params) return <NotFoundCard />;
  return (
    <PublicFrame>
      <NotFoundContent />
    </PublicFrame>
  );
}
