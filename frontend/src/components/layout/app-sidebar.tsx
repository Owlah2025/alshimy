"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTheme } from "next-themes";
import { Globe, LogOut, Menu, Moon, Pin, PinOff, Sun, type LucideIcon } from "lucide-react";
import { BirdMark } from "@/components/brand/bird-mark";
import { Wordmark } from "@/components/brand/wordmark";
import { useSwitchLanguage } from "@/components/common/language-toggle";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { useLocale } from "@/lib/i18n/locale-provider";
import { cn } from "@/lib/utils";
import { useSignOut } from "./sign-out-button";
import { currentEntryHref, readPinned, SIDEBAR_PIN_ATTRIBUTE, writePinned } from "./sidebar-model";

/** `count` is an orange badge for work waiting behind the entry, as in the V3 prototype; zero shows none. */
export type SidebarEntry = { key: string; href: string; label: string; icon: LucideIcon; count?: number };
export type SidebarGroup = { key: string; heading?: string; entries: SidebarEntry[] };

/**
 * The one frame every signed-in role works in (D-119 item 13).
 *
 * Admin, Instructor and Student screens share it: an icon-first rail at the reading edge that widens
 * over the page — never pushing it — while a pointer rests on it or keyboard focus is inside it, an
 * optional pin that keeps it open and gives it its own column, and below the tablet breakpoint a
 * menu button that opens the same navigation as a drawer, with nothing that depends on hover.
 *
 * Every entry keeps its label in the accessibility tree at every width: the rail hides labels by
 * opacity, not by removal, so a collapsed rail still announces "Users", not "link". The current
 * page is marked four ways at once — background, weight, a bar on the inline-start edge, and
 * `aria-current="page"` — so it never rests on colour alone.
 *
 * It owns no `<main>`: workspace pages render their own, and the learning frame wraps its children
 * in one. It renders no skip link either; the root layout's is the only one.
 */
export function AppSidebarShell({
  navLabel,
  groups,
  testID,
  dir,
  children,
}: {
  navLabel: string;
  groups: SidebarGroup[];
  testID: string;
  dir: "ltr" | "rtl";
  children: React.ReactNode;
}) {
  const { t } = useLocale();
  const pathname = usePathname() ?? "/";
  const [pinned, setPinned] = React.useState(false);
  const [drawerOpen, setDrawerOpen] = React.useState(false);
  // Widened by a pointer that is actually moving over the rail, not by CSS :hover. A cursor that
  // merely rests where the rail is when a page loads (or where a page scrolls under it) would
  // otherwise open an overlay over the content the reader was about to click.
  const [pointerOpen, setPointerOpen] = React.useState(false);

  // The width comes from an attribute on <html> that the head script sets before the first paint
  // (SIDEBAR_PIN_BOOTSTRAP), so a pinned sidebar never jumps. React state only drives the pin
  // control's own label and pressed state, which the server cannot know and reads after mount.
  React.useEffect(() => {
    setPinned(readPinned(window.localStorage));
  }, []);

  const togglePinned = () => {
    const next = !pinned;
    setPinned(next);
    writePinned(window.localStorage, next);
    if (next) document.documentElement.setAttribute(SIDEBAR_PIN_ATTRIBUTE, "true");
    else document.documentElement.removeAttribute(SIDEBAR_PIN_ATTRIBUTE);
  };

  const current = currentEntryHref(
    pathname,
    groups.flatMap((group) => group.entries.map((entry) => entry.href)),
  );

  return (
    <div dir={dir} data-sidebar-pinned={pinned ? "true" : "false"} className="min-h-screen bg-background md:flex">
      {/* Phones: a banner with the menu button. The drawer is a modal dialog, so Esc closes it and
          focus returns to this button. */}
      <header className="sticky top-0 z-40 flex h-14 items-center gap-3 border-b border-border bg-background/90 px-4 backdrop-blur-md md:hidden">
        <Sheet open={drawerOpen} onOpenChange={setDrawerOpen}>
          <SheetTrigger asChild>
            <Button variant="outline" size="icon" aria-label={t.meta.openMenu} data-testid="sidebar-menu-button">
              <Menu className="size-5" aria-hidden />
            </Button>
          </SheetTrigger>
          <SheetContent
            side="left"
            closeLabel={t.meta.closeMenu}
            className="w-[min(86vw,300px)] gap-0 p-0"
            data-testid={`${testID}-drawer`}
          >
            <SheetTitle className="sr-only">{navLabel}</SheetTitle>
            <SidebarBody
              navLabel={navLabel}
              groups={groups}
              current={current}
              mode="drawer"
              onNavigate={() => setDrawerOpen(false)}
            />
          </SheetContent>
        </Sheet>
        <BrandLink expanded />
      </header>

      {/* Tablets and wider: the rail. The aside reserves the rail's width (or the pinned width);
          the panel inside it is what widens, over the page, under a moving pointer or keyboard
          focus. Pinned, or on a touch screen where nothing hovers, it is open and takes its own
          column. */}
      <aside
        data-testid={testID}
        data-pointer-open={pointerOpen ? "true" : "false"}
        onPointerMove={(event) => {
          if (event.pointerType === "mouse" && !pointerOpen) setPointerOpen(true);
        }}
        onPointerLeave={() => setPointerOpen(false)}
        className={cn(
          "group/sidebar relative hidden w-[68px] shrink-0 md:block",
          OPEN_COLUMN,
        )}
      >
        <div className="sticky top-0 h-screen">
          <div
            data-testid={`${testID}-panel`}
            className={cn(
              "absolute inset-y-0 start-0 z-50 flex w-[68px] flex-col overflow-hidden border-e border-border bg-card transition-[width,box-shadow] duration-200 ease-out motion-reduce:transition-none",
              "group-has-[:focus-visible]/sidebar:w-[248px] group-has-[:focus-visible]/sidebar:shadow-xl group-data-[pointer-open=true]/sidebar:w-[248px] group-data-[pointer-open=true]/sidebar:shadow-xl",
              OPEN_COLUMN,
              "[html[data-sidebar-pinned=true]_&]:!shadow-none [@media(pointer:coarse)]:!shadow-none",
            )}
          >
            <SidebarBody
              navLabel={navLabel}
              groups={groups}
              current={current}
              mode="rail"
              pinned={pinned}
              onTogglePinned={togglePinned}
            />
          </div>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">{children}</div>
    </div>
  );
}

/**
 * Open as its own column: pinned (the <html> attribute the head script and the pin control set), or
 * on a screen whose primary pointer is touch, where there is no hover to widen a rail and labels
 * hidden behind one would never be read.
 */
const OPEN_COLUMN = "[html[data-sidebar-pinned=true]_&]:w-[248px] [@media(pointer:coarse)]:w-[248px]";

type BodyMode = "rail" | "drawer";

/** Classes that show a label always (drawer) or only while the rail is widened, pinned or touched. */
function revealClass(mode: BodyMode): string {
  return mode === "rail"
    ? "opacity-0 transition-opacity duration-150 motion-reduce:transition-none group-data-[pointer-open=true]/sidebar:opacity-100 group-has-[:focus-visible]/sidebar:opacity-100 [html[data-sidebar-pinned=true]_&]:opacity-100 [@media(pointer:coarse)]:opacity-100"
    : "opacity-100";
}

function SidebarBody({
  navLabel,
  groups,
  current,
  mode,
  pinned = false,
  onTogglePinned,
  onNavigate,
}: {
  navLabel: string;
  groups: SidebarGroup[];
  current: string | null;
  mode: BodyMode;
  pinned?: boolean;
  onTogglePinned?: () => void;
  onNavigate?: () => void;
}) {
  const reveal = revealClass(mode);
  const navRef = React.useRef<HTMLElement>(null);
  // A long list (the Admin workspace) scrolls inside the sidebar; the page being read must still be
  // in view there, or the one entry that says where the reader is would be below the fold.
  // The list itself is scrolled, never the entry: scrolling the entry into view would also move the browser's
  // sequential focus starting point, and the next Tab would skip the page's skip link.
  React.useEffect(() => {
    const nav = navRef.current;
    const marked = nav?.querySelector<HTMLElement>('[aria-current="page"]');
    if (!nav || !marked) return;
    const view = nav.getBoundingClientRect();
    const entry = marked.getBoundingClientRect();
    if (entry.bottom > view.bottom) nav.scrollTop += entry.bottom - view.bottom + 8;
    else if (entry.top < view.top) nav.scrollTop -= view.top - entry.top + 8;
  }, [current]);
  return (
    <div className="flex h-full min-h-0 w-full flex-col">
      <div className="flex h-[60px] shrink-0 items-center px-[18px]">
        {mode === "drawer" ? null : <BrandLink revealClassName={reveal} />}
      </div>
      <nav
        ref={navRef}
        aria-label={navLabel}
        data-testid={mode === "drawer" ? "sidebar-navigation-drawer" : "sidebar-navigation"}
        className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-2.5 py-2"
      >
        {groups.map((group) => (
          <div key={group.key} className="mb-1 last:mb-0">
            {group.heading ? (
              <p
                className={cn(
                  "h-8 truncate px-2.5 pb-1 pt-3 text-[0.72rem] font-bold uppercase leading-none tracking-[0.06em] text-muted-foreground",
                  reveal,
                )}
              >
                {group.heading}
              </p>
            ) : null}
            <ul className="flex flex-col gap-0.5">
              {group.entries.map((entry) => {
                const isCurrent = entry.href === current;
                const Icon = entry.icon;
                return (
                  <li key={entry.key}>
                    <Link
                      href={entry.href}
                      aria-current={isCurrent ? "page" : undefined}
                      data-testid={`sidebar-link-${entry.key}`}
                      onClick={onNavigate}
                      className={cn(
                        "relative flex min-h-11 items-center gap-3 whitespace-nowrap rounded-md px-3 text-[15px] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                        isCurrent
                          ? "bg-gx-blue-50 font-bold text-primary before:absolute before:inset-y-2.5 before:-start-2.5 before:w-[3px] before:rounded-full before:bg-primary dark:bg-primary/15"
                          : "font-medium text-gx-ink-700 hover:bg-muted hover:text-foreground dark:text-muted-foreground",
                      )}
                    >
                      <Icon className="size-5 shrink-0" aria-hidden />
                      <span className={cn("truncate", reveal)}>{entry.label}</span>
                      {entry.count ? (
                        <span
                          data-testid={`sidebar-count-${entry.key}`}
                          className={cn(
                            "ms-auto min-w-[22px] rounded-full bg-gx-orange px-[7px] text-center text-[0.72rem] font-bold text-gx-navy",
                            reveal,
                          )}
                        >
                          {entry.count}
                        </span>
                      ) : null}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>
      <div className="shrink-0 border-t border-border px-2.5 py-2">
        <SidebarControls reveal={reveal} pinned={pinned} onTogglePinned={mode === "drawer" ? undefined : onTogglePinned} />
      </div>
    </div>
  );
}

function BrandLink({ expanded = false, revealClassName }: { expanded?: boolean; revealClassName?: string }) {
  const { t } = useLocale();
  return (
    <Link
      href="/"
      aria-label={t.meta.logoHomeAria}
      // The box stays inside the sidebar. In the narrow rail the wordmark is hidden but still laid
      // out; without the bound the link reached over the page beside it (in RTL, over the lesson
      // breadcrumb), which accessibility checks read as an obscured target.
      className="inline-flex min-w-0 max-w-full items-center gap-2.5 overflow-hidden rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <BirdMark className="size-[30px] shrink-0" />
      <span className={cn(expanded ? "opacity-100" : revealClassName)}>
        <Wordmark />
      </span>
    </Link>
  );
}

/** Language, theme, sign out and pin, as rows that read the same collapsed or open. */
function SidebarControls({
  reveal,
  pinned,
  onTogglePinned,
}: {
  reveal: string;
  pinned: boolean;
  onTogglePinned?: () => void;
}) {
  const { t } = useLocale();
  const switchLanguage = useSwitchLanguage();
  const { resolvedTheme, setTheme } = useTheme();
  const { signOut, signingOut } = useSignOut();
  const [mounted, setMounted] = React.useState(false);
  React.useEffect(() => setMounted(true), []);
  const isDark = resolvedTheme === "dark";

  return (
    <ul className="flex flex-col gap-0.5">
      <li>
        <ControlRow icon={Globe} label={t.meta.switchToAria} reveal={reveal} onClick={switchLanguage} testID="sidebar-language" />
      </li>
      <li>
        <ControlRow
          icon={isDark ? Sun : Moon}
          label={t.meta.themeToggleAria}
          reveal={reveal}
          pressed={mounted ? isDark : undefined}
          onClick={() => setTheme(isDark ? "light" : "dark")}
          testID="sidebar-theme"
        />
      </li>
      <li>
        <ControlRow
          icon={LogOut}
          label={signingOut ? t.auth.session.signingOut : t.auth.session.signOut}
          reveal={reveal}
          disabled={signingOut}
          onClick={() => void signOut()}
          testID="sidebar-sign-out"
        />
      </li>
      {onTogglePinned ? (
        <li className="[@media(pointer:coarse)]:hidden">
          <ControlRow
            icon={pinned ? PinOff : Pin}
            label={pinned ? t.nav.unpinSidebar : t.nav.pinSidebar}
            reveal={reveal}
            pressed={pinned}
            onClick={onTogglePinned}
            testID="sidebar-pin"
          />
        </li>
      ) : null}
    </ul>
  );
}

function ControlRow({
  icon: Icon,
  label,
  reveal,
  onClick,
  pressed,
  disabled,
  testID,
}: {
  icon: LucideIcon;
  label: string;
  reveal: string;
  onClick: () => void;
  pressed?: boolean;
  disabled?: boolean;
  testID: string;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={pressed}
      disabled={disabled}
      data-testid={testID}
      className="flex min-h-11 w-full items-center gap-3 whitespace-nowrap rounded-md px-3 text-start text-[15px] font-medium text-gx-ink-700 transition-colors hover:bg-muted hover:text-foreground dark:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60"
    >
      <Icon className="size-5 shrink-0" aria-hidden />
      <span className={cn("truncate", reveal)}>{label}</span>
    </button>
  );
}
