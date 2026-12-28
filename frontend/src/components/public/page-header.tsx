import Link from "next/link";
import { Search } from "lucide-react";
import { MenuDrawer } from "@/components/layout/menu-drawer";
import { Button } from "@/components/ui/button";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The header of a titled page (Series and Schedule artboards): the menu button, the page's title in
 * Amiri and the search link, or another `link` in its place, with an optional row of tabs under them. It
 * stays on top below 1024px. From 1024px the desktop header has the menu and the search, and this is the
 * page's title alone, over a page as wide as the container or, when it is `narrow`, as a form.
 */
export function PageHeader({
  title,
  search = true,
  link,
  narrow = false,
  children,
}: {
  title: string;
  search?: boolean;
  /** `filled`: as a button (QA artboard). */
  link?: { href: string; label: string; filled?: boolean };
  narrow?: boolean;
  children?: React.ReactNode;
}) {
  return (
    <header
      className={cn(
        "sticky top-0 z-40 border-b border-border bg-background lg:static lg:z-auto lg:mx-auto lg:w-full lg:border-0 lg:px-6 lg:pt-12",
        narrow ? "lg:max-w-[768px]" : "lg:max-w-container",
      )}
      data-bar={children ? "tabs" : undefined}
      data-testid="page-header"
    >
      <div className="flex min-h-14 items-center justify-between px-2 lg:min-h-0 lg:px-0">
        <span className="size-11 lg:hidden">
          <MenuDrawer />
        </span>
        <h1 className="text-h2 text-heading lg:text-display">{title}</h1>
        {link?.filled ? (
          <Button asChild size="sm" className="me-2 lg:hidden">
            <Link href={link.href}>{link.label}</Link>
          </Button>
        ) : link ? (
          <Link
            href={link.href}
            className="flex h-11 items-center rounded-md px-2 text-sm font-medium text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:hidden"
          >
            {link.label}
          </Link>
        ) : (
          <span className="size-11 lg:hidden">
            {search ? (
              <Link
                href="/search"
                aria-label={strings.layout.searchAria}
                className="flex size-11 items-center justify-center rounded-md text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Search className="size-[22px]" strokeWidth={1.75} aria-hidden />
              </Link>
            ) : null}
          </span>
        )}
      </div>
      {children}
    </header>
  );
}
