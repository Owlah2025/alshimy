import Link from "next/link";

export type LinkLine = { id: string | number; href: string; title: string; facts: (string | null)[] };

/** Lines that lead somewhere, each with what is known of it under its title (Search artboard). */
export function LinkLines({ lines }: { lines: LinkLine[] }) {
  return (
    <ul className="overflow-hidden rounded-lg border border-border bg-card">
      {lines.map(({ id, href, title, facts }) => (
        <li key={id} className="border-b border-table-line last:border-b-0">
          <Link
            href={href}
            prefetch={false}
            className="flex flex-col gap-0.5 px-3.5 py-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
          >
            <span className="text-[15px] font-semibold leading-[1.6]">{title}</span>
            <span className="text-caption text-muted-foreground">{facts.filter(Boolean).join(" · ")}</span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
