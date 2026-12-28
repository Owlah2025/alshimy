import { siteConfig } from "../config/site";

/** The addresses of public records. Their names are Arabic, so each is escaped here, once. */
export function seriesHref(slug: string): string {
  return `/series/${encodeURIComponent(slug)}`;
}

export function lessonHref(seriesSlug: string, number: number): string {
  return `${seriesHref(seriesSlug)}/${number}`;
}

/** The page of a series' exam, with its rules. */
export function examHref(seriesSlug: string): string {
  return `/exams/${encodeURIComponent(seriesSlug)}`;
}

/** An attempt of the student who reads this. */
export function attemptHref(id: string): string {
  return `/me/attempts/${encodeURIComponent(id)}`;
}

export function lectureHref(slug: string): string {
  return `/lectures/${encodeURIComponent(slug)}`;
}

export function categoryHref(slug: string): string {
  return `/category/${encodeURIComponent(slug)}`;
}

/** A published question: its number stays, and the words are those of its title now (spec 006, research R11). */
export function questionHref({ number, slug }: { number: number; slug: string }): string {
  return `/qa/${number}-${encodeURIComponent(slug)}`;
}

/** Whether two paths are one page. A browser and this file may escape the same Arabic name differently. */
export function samePage(one: string, other: string): boolean {
  const plain = (path: string) => {
    try {
      return decodeURIComponent(path);
    } catch {
      return path;
    }
  };
  return plain(one) === plain(other);
}

/** The full address of a page, for sharing and for search engines. */
export function absoluteUrl(path: string): string {
  return path === "/" ? siteConfig.url : `${siteConfig.url}${path}`;
}
