/**
 * What a public address holds, read strictly: anything malformed is null, and the page answers 404
 * (spec 003, research R4).
 */
export type QueryValue = string | string[] | undefined;

/** The name in an address. Next.js hands Arabic over percent-encoded, and a broken escape throws. */
export function slugParam(value: string): string | null {
  try {
    return decodeURIComponent(value).normalize("NFC") || null;
  } catch {
    return null;
  }
}

/** A lesson's number, in its one spelling: `/03` is not a second address of lesson 3. */
export function lessonNumberParam(value: string): number | null {
  return /^(0|[1-9][0-9]{0,5})$/.test(value) ? Number(value) : null;
}

/** The page of a list; without one, the first. */
export function pageParam(value: QueryValue): number | null {
  if (value === undefined) return 1;
  return typeof value === "string" && /^[1-9][0-9]{0,5}$/.test(value) ? Number(value) : null;
}

/** A filter or a search text. Given twice, it is unknown, like any other value no list has. */
export function textParam(value: QueryValue): string {
  return typeof value === "string" ? value : (value?.join(",") ?? "");
}

/** The path of an API read, with its name escaped and its empty filters left out. */
export function publicPath(segments: (string | number)[], query: Record<string, string | number> = {}): string {
  const path = segments.map((segment) => `/${encodeURIComponent(segment)}`).join("");
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) if (value !== "") search.set(key, String(value));
  return search.size > 0 ? `${path}?${search}` : path;
}
