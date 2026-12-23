/** An address of this site becomes its path, so that a link copied from the browser stays inside the site. */
export function ownPath(link: string, origin: string): string {
  const typed = link.trim();
  if (typed !== origin && !typed.startsWith(`${origin}/`)) return typed;
  return typed.slice(origin.length) || "/";
}
