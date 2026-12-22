import { jsonLd } from "@/lib/seo/json-ld";

/** Structured data for search engines, escaped by `jsonLd`. */
export function JsonLd({ things }: { things: (Parameters<typeof jsonLd>[0] | null)[] }) {
  return things.map((thing) =>
    thing ? (
      <script key={thing["@type"]} type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLd(thing) }} />
    ) : null,
  );
}
