import Link from "next/link";

export type PageLink = { label: string; href: string };

/**
 * The other pages of a long list, each one press away (D6): the «الدروس 9 – 42» row of the SeriesDetail
 * artboard, once for every page that is not open.
 */
export function Pager({ label, pages }: { label: string; pages: PageLink[] }) {
  if (pages.length === 0) return null;
  return (
    <nav aria-label={label} className="mt-3">
      <ul className="grid auto-rows-fr grid-cols-[repeat(auto-fit,minmax(150px,1fr))] gap-2">
        {pages.map((page) => (
          <li key={page.href}>
            <Link
              href={page.href}
              prefetch={false}
              className="flex min-h-11 items-center justify-center rounded-md border border-input text-sm font-medium text-primary hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              {page.label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}

/**
 * The pages of a list by the places of their first and last entries, without the open one. The first page
 * is the list's own address, so it has no number there.
 */
export function otherPages(
  list: { total: number; page: number; page_size: number },
  link: (page: number | "", from: number, to: number) => PageLink,
): PageLink[] {
  const count = Math.ceil(list.total / list.page_size);
  return Array.from({ length: count }, (_, index) => index + 1)
    .filter((page) => page !== list.page)
    .map((page) => link(page === 1 ? "" : page, (page - 1) * list.page_size + 1, Math.min(page * list.page_size, list.total)));
}
