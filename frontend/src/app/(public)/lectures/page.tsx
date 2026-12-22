import type { Metadata } from "next";
import { ComingSoon } from "@/components/layout/coming-soon";
import { SitePage } from "@/components/public/page-main";
import { strings } from "@/lib/strings";

const title = strings.layout.items.lecturesLong;

export const metadata: Metadata = { title };

/** `/lectures`: a coming-soon page in 001 (`contracts/ui-routes.md`). */
export default function Page() {
  return (
    <SitePage>
      <ComingSoon title={title} />
    </SitePage>
  );
}
