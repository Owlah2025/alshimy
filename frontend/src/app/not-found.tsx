import type { Metadata } from "next";
import { NotFoundContent } from "@/components/public/not-found-content";
import { PublicFrame } from "@/components/public/public-frame";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.notFound.title };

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
