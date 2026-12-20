"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { activeBottomItem, bottomItems } from "@/components/layout/navigation";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The bottom navigation below 1024px (NavBar artboard): four equal 64px-high targets on a white bar
 * with a hairline above. The active item, taken from the path, is navy at weight 600; the others
 * are muted. Fixed to the bottom of the viewport, above the device's home indicator.
 */
export function BottomNav() {
  const pathname = usePathname() ?? "/";
  const active = activeBottomItem(pathname);

  return (
    <nav
      aria-label={strings.nav.primaryNavigation}
      className="fixed inset-x-0 bottom-0 z-40 grid grid-cols-4 border-t border-border bg-card pb-[env(safe-area-inset-bottom)] lg:hidden"
      data-testid="bottom-nav"
    >
      {bottomItems.map((item) => {
        const on = item.id === active;
        return (
          <Link
            key={item.id}
            href={item.href}
            aria-current={on ? "page" : undefined}
            data-active={on ? "true" : undefined}
            className={cn(
              "flex h-16 flex-col items-center justify-center gap-[3px] text-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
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
