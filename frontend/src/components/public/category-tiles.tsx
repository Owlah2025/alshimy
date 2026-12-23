import Link from "next/link";
import type { CategoryCount } from "@/lib/api/public-types";
import { countOf } from "@/lib/formatters/count";
import { categoryHref } from "@/lib/public-links";

/** تصفّح حسب العلم: a tile per علم that has public content, with its count from 1024px (Main and HomeDesktop artboards). */
export function CategoryTiles({ categories }: { categories: CategoryCount[] }) {
  return (
    <ul className="mt-2.5 grid grid-cols-3 gap-2 lg:mt-3.5 lg:grid-cols-[repeat(auto-fill,minmax(160px,1fr))] lg:gap-3">
      {categories.map((category) => (
        <li key={category.slug}>
          <Link
            href={categoryHref(category.slug)}
            prefetch={false}
            className="flex h-full min-h-12 flex-col items-center justify-center gap-0.5 rounded-md border border-border bg-card px-1 py-2 text-center text-[15px] font-medium text-heading transition-colors duration-fast hover:border-input focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:min-h-[76px] lg:rounded-lg"
          >
            <span className="lg:font-display lg:text-[22px] lg:font-bold lg:leading-[1.5]">{category.name}</span>
            <span className="hidden text-caption font-normal text-muted-foreground lg:inline">
              {category.series_count > 0 ? countOf(category.series_count, "series") : countOf(category.item_count, "sermon")}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
