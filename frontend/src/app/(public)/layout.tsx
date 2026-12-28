import { SiteFooter } from "@/components/layout/site-footer";
import { PublicFrame } from "@/components/public/public-frame";

/**
 * Every public page is rendered for the request that asks for it, never served from a copy: a record
 * that an admin hides is gone on the next load (spec 003, FR-004, research R3). The line is here, once
 * for the whole group. For the same reason the group has no `loading.tsx`, which would send status 200
 * before the page knows that its record is missing (research R4).
 */
export const dynamic = "force-dynamic";

export default function PublicLayout({ children }: { children: React.ReactNode }) {
  return <PublicFrame footer={<SiteFooter />}>{children}</PublicFrame>;
}
