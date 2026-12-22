import type { Metadata } from "next";
import { ComingSoon } from "@/components/layout/coming-soon";
import { SitePage } from "@/components/public/page-main";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

const title = strings.layout.items.exams;

export async function generateMetadata(): Promise<Metadata> {
  return pageMetadata(await getSite(), { title, path: "/exams" });
}

/** `/exams`: a coming-soon page in 001 (`contracts/ui-routes.md`). */
export default function Page() {
  return (
    <SitePage>
      <ComingSoon title={title} />
    </SitePage>
  );
}
