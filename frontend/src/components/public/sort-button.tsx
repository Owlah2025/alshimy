import Link from "next/link";

/** The quiet text button that turns a list to its other order (SeriesDetail artboard, D1). It names what it does. */
export function SortButton({ href, label }: { href: string; label: string }) {
  return (
    <Link
      href={href}
      prefetch={false}
      scroll={false}
      className="inline-flex min-h-11 shrink-0 items-center rounded-md text-sm font-medium text-primary hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {label}
    </Link>
  );
}
