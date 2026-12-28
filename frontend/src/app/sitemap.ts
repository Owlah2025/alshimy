import type { MetadataRoute } from "next";
import { readSitemap } from "@/lib/api/public";
import { absoluteUrl } from "@/lib/public-links";

/** Read on every visit, so a record an admin hides leaves the site map too (FR-004, research R3). */
export const dynamic = "force-dynamic";

/** The pages of the site itself that have content. The ones still to come and the search are not here. */
const SITE_PAGES = ["/", "/series", "/lectures", "/exams", "/schedule", "/ask", "/qa", "/about", "/privacy"];

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const pages = await readSitemap();
  return [
    ...SITE_PAGES.map((path) => ({ url: absoluteUrl(path) })),
    ...pages.map(({ path, updated_at }) => ({ url: absoluteUrl(path), lastModified: updated_at })),
  ];
}
