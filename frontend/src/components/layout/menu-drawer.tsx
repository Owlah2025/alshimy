"use client";

import * as React from "react";
import Link from "next/link";
import * as Dialog from "@radix-ui/react-dialog";
import { useTheme } from "next-themes";
import { ChevronLeft, Lock, Menu, Moon, UserRound, X } from "lucide-react";
import { Switch } from "@/components/ui/switch";
import { accountSection, askSection, isOpen, menuItems, openItems } from "@/components/layout/navigation";
import { useSite } from "@/components/site-provider";
import { useAccountHref } from "@/lib/identity/use-account-href";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const rowClass =
  "flex h-[52px] items-center gap-[14px] px-5 text-base font-medium text-foreground transition-colors duration-fast hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring";
const tileClass = "flex size-9 shrink-0 items-center justify-center rounded-md [&_svg]:size-[18px]";

/**
 * The menu (Menu artboard): a Radix dialog that slides in from the start side, the right in RTL.
 *
 * Radix traps focus inside it, closes it on Escape and on a tap outside, and returns focus to the
 * menu button. A navy band carries the sheikh's name, the mosque line and the close button; under it
 * the open sections, the dark-mode switch, the admin entry, and the حسابي (007) and اسأل الشيخ (006) buttons.
 * The slide is skipped when the device asks for reduced motion (`globals.css`).
 */
export function MenuDrawer() {
  const site = useSite();
  const account = useAccountHref(accountSection.href);
  const [open, setOpen] = React.useState(false);
  const { resolvedTheme, setTheme } = useTheme();
  const [mounted, setMounted] = React.useState(false);
  React.useEffect(() => setMounted(true), []);
  const dark = mounted && resolvedTheme === "dark";
  const close = () => setOpen(false);

  return (
    <Dialog.Root open={open} onOpenChange={setOpen}>
      <Dialog.Trigger
        aria-label={strings.layout.menu}
        className="flex size-11 items-center justify-center rounded-md text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        data-testid="menu-button"
      >
        <Menu className="size-6" strokeWidth={1.75} aria-hidden />
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-sh-navy-900/45 data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0" />
        <Dialog.Content
          className="fixed inset-y-0 start-0 z-50 flex w-full max-w-[390px] flex-col bg-background shadow-lg data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:duration-base data-[state=open]:duration-slow data-[state=closed]:slide-out-to-right data-[state=open]:slide-in-from-right"
          data-testid="menu-drawer"
        >
          <div className="bg-pattern pb-5 pe-2 ps-4 pt-3 text-sh-ivory">
            <div className="flex items-center justify-between">
              <Dialog.Title className="ps-2 font-display text-[22px] font-bold leading-normal text-sh-ivory">
                {site.sheikhName}
              </Dialog.Title>
              <Dialog.Close
                aria-label={strings.layout.closeMenu}
                className="flex size-11 items-center justify-center rounded-md text-sh-ivory focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300"
              >
                <X className="size-[22px]" strokeWidth={1.75} aria-hidden />
              </Dialog.Close>
            </div>
            <Dialog.Description className="me-0 ms-2 mt-0.5 text-small text-on-navy-muted">
              {site.mosqueLine}
            </Dialog.Description>
          </div>

          <nav aria-label={strings.layout.sections} className="flex-1 overflow-y-auto py-2">
            {openItems(menuItems).map((item) => (
              <Link key={item.id} href={item.href} onClick={close} className={rowClass}>
                <span className={cn(tileClass, "bg-sh-navy-50 text-sh-navy-700 dark:bg-secondary dark:text-primary")}>
                  <item.icon strokeWidth={1.75} aria-hidden />
                </span>
                <span className="flex-1">{item.label}</span>
                <ChevronLeft className="size-[18px] text-chevron" strokeWidth={1.75} aria-hidden />
              </Link>
            ))}

            <div className="mx-5 my-2 h-px bg-border" />

            <div className={cn(rowClass, "hover:bg-transparent")}>
              <label htmlFor="menu-dark-mode" className="flex flex-1 cursor-pointer items-center gap-[14px]">
                <span className={cn(tileClass, "bg-badge-ongoing text-badge-ongoing-foreground")}>
                  <Moon strokeWidth={1.75} aria-hidden />
                </span>
                <span className="flex-1">{strings.layout.darkMode}</span>
              </label>
              <Switch
                id="menu-dark-mode"
                checked={dark}
                onCheckedChange={(on) => setTheme(on ? "dark" : "light")}
                data-testid="dark-mode-switch"
              />
            </div>

            {/* A page load, see enter.ts. */}
            <a href="/admin" onClick={close} className={rowClass}>
              <span className={cn(tileClass, "bg-sh-navy-900 text-sh-gold-300")}>
                <Lock strokeWidth={1.75} aria-hidden />
              </span>
              <span className="flex-1">
                {strings.layout.admin}{" "}
                <span className="text-caption text-muted-foreground">{strings.layout.adminHint}</span>
              </span>
            </a>
          </nav>

          {isOpen(accountSection) || isOpen(askSection) ? (
            <div className="flex gap-2.5 border-t border-border px-5 pb-[18px] pt-[14px]">
              {isOpen(accountSection) ? (
                <Link
                  href={account}
                  onClick={close}
                  className="flex h-[46px] flex-1 items-center justify-center gap-2 rounded-md bg-primary text-[15px] font-semibold text-primary-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
                >
                  <UserRound className="size-[18px]" strokeWidth={1.75} aria-hidden />
                  {strings.layout.account}
                </Link>
              ) : null}
              {isOpen(askSection) ? (
                <Link
                  href={askSection.href}
                  onClick={close}
                  className="flex h-[46px] flex-1 items-center justify-center rounded-md border border-sh-gold-500 text-[15px] font-semibold text-sh-gold-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 dark:text-sh-gold-300"
                >
                  {strings.layout.askSheikh}
                </Link>
              ) : null}
            </div>
          ) : null}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
