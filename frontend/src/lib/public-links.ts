/** The addresses of public records. Their names are Arabic, so each is escaped here, once. */
export function seriesHref(slug: string): string {
  return `/series/${encodeURIComponent(slug)}`;
}

export function lessonHref(seriesSlug: string, number: number): string {
  return `${seriesHref(seriesSlug)}/${number}`;
}
