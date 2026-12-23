import Link from "next/link";
import { chipClass } from "@/components/ui/chip";
import { cn } from "@/lib/utils";

export type FilterChip = { label: string; href: string; active: boolean };

/**
 * The row of filter chips (Series artboard). Each is a link, so a filtered list has an address that can
 * be shared, the back button works, and the filters work without JavaScript (FR-014, FR-033). A row that
 * can be wider than the phone is `wide`: it scrolls sideways, from edge to edge.
 */
export function FilterChips({ label, chips, wide = false }: { label: string; chips: FilterChip[]; wide?: boolean }) {
  return (
    <nav aria-label={label} className={wide ? "-mx-4 lg:mx-0" : undefined}>
      <ul className={cn("flex gap-2 py-1 lg:flex-wrap", wide && "scrollbar-none overflow-x-auto px-4 lg:px-0")}>
        {chips.map((chip) => (
          <li key={chip.href + chip.label} className="shrink-0">
            <Link
              href={chip.href}
              prefetch={false}
              scroll={false}
              aria-current={chip.active ? "true" : undefined}
              className={chipClass(chip.active)}
            >
              {chip.label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
