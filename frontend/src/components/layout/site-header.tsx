"use client";

import Link from "next/link";
import { Search } from "lucide-react";
import { StarMark } from "@/components/brand/star-mark";
import { MenuDrawer } from "@/components/layout/menu-drawer";
import { useSite } from "@/components/site-provider";
import { strings } from "@/lib/strings";

/**
 * The phone and tablet header (Main artboard, below 1024px): the menu button, the gold star with the
 * sheikh's short name, and the search link. 56px high on the page colour with a hairline under it.
 */
export function SiteHeader() {
  const site = useSite();
  return (
    <header
      className="sticky top-0 z-40 flex min-h-14 shrink-0 items-center justify-between border-b border-border bg-background px-2 lg:hidden"
      data-testid="site-header"
    >
      <MenuDrawer />
      <Link
        href="/"
        aria-label={`${site.sheikhShortName} — ${strings.meta.logoHomeAria}`}
        className="flex min-h-11 items-center gap-2 rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <StarMark size={22} />
        <span className="font-display text-[21px] font-bold text-heading">{site.sheikhShortName}</span>
      </Link>
      <Link
        href="/search"
        aria-label={strings.layout.searchAria}
        className="flex size-11 items-center justify-center rounded-md text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Search className="size-[22px]" strokeWidth={1.75} aria-hidden />
      </Link>
    </header>
  );
}
