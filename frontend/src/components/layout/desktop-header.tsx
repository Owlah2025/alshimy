"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Search, UserRound } from "lucide-react";
import { StarMark } from "@/components/brand/star-mark";
import { Container } from "@/components/layout/container";
import { accountSection, activeDesktopItem, askSection, desktopItems, isOpen, openItems } from "@/components/layout/navigation";
import { useSite } from "@/components/site-provider";
import { useAccountHref } from "@/lib/identity/use-account-href";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The header at 1024px and wider (HomeDesktop artboard): the star and the sheikh's full name, the
 * open sections with a gold underline on the active one, then search, حسابي (007) and اسأل الشيخ (006). At least
 * 72px high; it wraps rather than overflows on a narrow desktop window.
 */
export function DesktopHeader() {
  const site = useSite();
  const pathname = usePathname() ?? "/";
  const active = activeDesktopItem(pathname);
  const account = useAccountHref(accountSection.href);
  const focus = "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

  return (
    <header className="hidden border-b border-border bg-background lg:block" data-testid="desktop-header">
      <Container className="flex min-h-[72px] flex-wrap items-center justify-between gap-4 sm:px-6">
        <Link href="/" className={cn("flex items-center gap-2.5 rounded-md", focus)}>
          <StarMark size={26} />
          <span className="font-display text-2xl font-bold text-heading">{site.sheikhName}</span>
        </Link>
        <nav aria-label={strings.layout.sections} className="flex flex-wrap gap-1">
          {openItems(desktopItems).map((item) => {
            const on = item.id === active;
            return (
              <Link
                key={item.id}
                href={item.href}
                aria-current={on ? "page" : undefined}
                className={cn(
                  "flex h-10 items-center border-b-2 px-3 text-[15px]",
                  focus,
                  on ? "border-sh-gold-500 font-semibold text-heading" : "border-transparent text-nav-muted hover:text-heading",
                )}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>
        <div className="flex items-center gap-2">
          <Link
            href="/search"
            aria-label={strings.layout.searchAria}
            className={cn("flex size-11 items-center justify-center rounded-md text-heading", focus)}
          >
            <Search className="size-[22px]" strokeWidth={1.75} aria-hidden />
          </Link>
          {isOpen(accountSection) ? (
            <Link
              href={account}
              className={cn(
                "flex h-[42px] items-center gap-1.5 rounded-md border border-input px-[14px] font-medium text-foreground",
                focus,
              )}
            >
              <UserRound className="size-[18px]" strokeWidth={1.75} aria-hidden />
              {strings.layout.account}
            </Link>
          ) : null}
          {isOpen(askSection) ? (
            <Link
              href={askSection.href}
              className={cn(
                "flex h-[42px] items-center rounded-md bg-primary px-4 font-semibold text-primary-foreground",
                focus,
                "focus-visible:ring-offset-2",
              )}
            >
              {strings.layout.askSheikh}
            </Link>
          ) : null}
        </div>
      </Container>
    </header>
  );
}
