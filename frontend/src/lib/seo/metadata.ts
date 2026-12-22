import type { Metadata } from "next";
import type { SiteConfig } from "@/config/site";
import { pageParam, type QueryValue } from "../api/public-params";
import { absoluteUrl } from "../public-links";

/** How much of a description a search result shows. */
const DESCRIPTION_LENGTH = 160;

/** The share picture of a page without one of its own: the pattern and the star, without a name (`BR-G7`). */
export const DEFAULT_IMAGE = { url: "/og-default.png", width: 1200, height: 630 };

/** The first lines of what an admin wrote, on one line, cut between two words. */
export function excerpt(text: string): string {
  const line = text.replace(/\s+/g, " ").trim();
  if (line.length <= DESCRIPTION_LENGTH) return line;
  const cut = line.slice(0, DESCRIPTION_LENGTH + 1);
  const space = cut.lastIndexOf(" ");
  return `${space > 0 ? cut.slice(0, space) : line.slice(0, DESCRIPTION_LENGTH)}…`;
}

/**
 * The one address of a list. Its second page is another page to a search engine; a filter or an order only
 * shows the same records again, and a page of such a view is no page of the whole list.
 */
export function listPath(path: string, page: QueryValue, filtered: unknown): string {
  const number = pageParam(page) ?? 1;
  return number > 1 && !filtered ? `${path}?page=${number}` : path;
}

/**
 * What a public page tells search engines and the apps a link is shared in (spec 003, research R13).
 * `path` is the page's one address: a filter or an order in the address the visitor used is not in it. A
 * text that is missing adds nothing, never an empty or a bracketed value (FR-040).
 */
export function pageMetadata(
  site: SiteConfig,
  page: { title: string; path: string; description?: string; image?: string | null },
): Metadata {
  const description = excerpt(page.description ?? "") || excerpt(site.mosqueLine) || undefined;
  const images = [page.image ? { url: page.image } : DEFAULT_IMAGE];
  return {
    title: page.title,
    description,
    alternates: { canonical: absoluteUrl(page.path) },
    openGraph: {
      type: "website",
      locale: "ar_AR",
      siteName: site.name,
      url: absoluteUrl(page.path),
      title: page.title,
      description,
      images,
    },
    twitter: { card: "summary_large_image", title: page.title, description, images },
  };
}
