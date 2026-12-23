import type { Metadata } from "next";
import { NotFoundContent } from "@/components/public/not-found-content";
import { PublicFrame } from "@/components/public/public-frame";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.notFound.title };

/** On request, as the public pages: made at build time, it would show the settings of a site that has none yet. */
export const dynamic = "force-dynamic";

/**
 * For an address that no page has. Next.js has one such page for the whole site, so a wrong address
 * under `/admin` shows it too (D16 of spec 003).
 */
export default function NotFound() {
  return (
    <PublicFrame>
      <NotFoundContent />
    </PublicFrame>
  );
}
