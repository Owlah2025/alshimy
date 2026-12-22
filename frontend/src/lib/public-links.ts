import { siteConfig } from "../config/site";

/** The addresses of public records. Their names are Arabic, so each is escaped here, once. */
export function seriesHref(slug: string): string {
  return `/series/${encodeURIComponent(slug)}`;
}

export function lessonHref(seriesSlug: string, number: number): string {
  return `${seriesHref(seriesSlug)}/${number}`;
}

export function lectureHref(slug: string): string {
  return `/lectures/${encodeURIComponent(slug)}`;
}

export function categoryHref(slug: string): string {
  return `/category/${encodeURIComponent(slug)}`;
}

/** The full address of a page, for sharing and for search engines. */
export function absoluteUrl(path: string): string {
  return path === "/" ? siteConfig.url : `${siteConfig.url}${path}`;
}
