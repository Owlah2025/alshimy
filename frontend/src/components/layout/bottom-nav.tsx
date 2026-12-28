"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { activeBottomItem, bottomItems, openItems } from "@/components/layout/navigation";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { useBars } from "./bars";

/** The open places share the width equally. */
const places = openItems(bottomItems);
const itemBox = "flex min-h-16 flex-col items-center justify-center gap-[3px] text-center text-xs";

/**
 * The bottom navigation below 1024px (NavBar artboard): equal targets, 64px high on a white bar
 * with a hairline above. The active item, taken from the path, is navy at weight 600; the others
 * are muted. Above the device's home indicator, at the bottom of the viewport, where `PublicFrame` puts it.
 */
export function BottomNav() {
  const pathname = usePathname() ?? "/";
  const active = activeBottomItem(pathname);
  if (!useBars()) return null;

  return (
    <nav
      aria-label={strings.nav.primaryNavigation}
      className="grid auto-cols-fr grid-flow-col border-t border-border bg-card pb-[env(safe-area-inset-bottom)] lg:hidden"
      data-testid="bottom-nav"
    >
      {places.map((item) => {
        const on = item.id === active;
        return (
          <Link
            key={item.id}
            href={item.href}
            aria-current={on ? "page" : undefined}
            data-active={on ? "true" : undefined}
            className={cn(
              itemBox,
              "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
              on ? "font-semibold text-primary" : "font-normal text-muted-foreground",
            )}
          >
            <item.icon className="size-[22px]" strokeWidth={1.75} aria-hidden />
            {item.label}
          </Link>
        );
      })}
    </nav>
  );
}

/**
 * The room that the bar needs after the footer. It holds the same labels, unseen, so it is as high as
 * the bar at any text size and above any home indicator, and the bar never covers the end of a page.
 */
export function BottomNavSpace() {
  if (!useBars()) return null;
  return (
    <div aria-hidden className="invisible grid auto-cols-fr grid-flow-col pb-[env(safe-area-inset-bottom)] lg:hidden">
      {places.map((item) => (
        <span key={item.id} className={cn(itemBox, "font-semibold")}>
          <item.icon className="size-[22px]" strokeWidth={1.75} />
          {item.label}
        </span>
      ))}
    </div>
  );
}
