import Link from "next/link";
import { Search } from "lucide-react";
import { MenuDrawer } from "@/components/layout/menu-drawer";
import { strings } from "@/lib/strings";

/**
 * The header of a titled page (Series and Schedule artboards): the menu button, the page's title in
 * Amiri and the search link, with an optional row of tabs under them. It stays on top below 1024px.
 * From 1024px the desktop header has the menu and the search, and this is the page's title alone.
 */
export function PageHeader({ title, search = true, children }: { title: string; search?: boolean; children?: React.ReactNode }) {
  return (
    <header
      className="sticky top-0 z-40 border-b border-border bg-background lg:static lg:z-auto lg:mx-auto lg:w-full lg:max-w-container lg:border-0 lg:px-6 lg:pt-12"
      data-bar={children ? "tabs" : undefined}
      data-testid="page-header"
    >
      <div className="flex min-h-14 items-center justify-between px-2 lg:min-h-0 lg:px-0">
        <span className="size-11 lg:hidden">
          <MenuDrawer />
        </span>
        <h1 className="text-h2 text-heading lg:text-display">{title}</h1>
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
      </div>
      {children}
    </header>
  );
}
