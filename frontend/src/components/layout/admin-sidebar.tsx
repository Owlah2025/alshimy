"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import * as Dialog from "@radix-ui/react-dialog";
import { ExternalLink, Menu, X } from "lucide-react";
import { AttentionNumber } from "@/components/admin/attention";
import { StarMark } from "@/components/brand/star-mark";
import { activeAdminItem, adminItems, openItems } from "@/components/layout/navigation";
import { useSite } from "@/components/site-provider";
import { strings } from "@/lib/strings";
import { useSendingFilms } from "@/lib/upload/upload-provider";
import { cn } from "@/lib/utils";

const focus = "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";
const iconButton = cn("flex size-11 items-center justify-center rounded-md text-sh-ivory", focus);

/** The star, the sheikh's short name and «لوحة التحكم». */
function AdminBrand() {
  const site = useSite();
  return (
    <span className="flex items-center gap-2.5">
      <StarMark size={24} />
      <span className="flex flex-col">
        <span className="font-display text-xl font-bold text-white">{site.sheikhShortName}</span>
        <span className="text-xs text-sh-gold-300">{strings.admin.title}</span>
      </span>
    </span>
  );
}

/** The open sections in order (navigation.ts says which feature brings each of the others), and «عرض الموقع» at the foot. */
function AdminLinks({ onChoose }: { onChoose?: () => void }) {
  const active = activeAdminItem(usePathname() ?? "/admin");
  // The site is outside the admin area, and leaving it would stop a film that is being sent.
  const sending = useSendingFilms();
  return (
    <>
      {openItems(adminItems).map((item) => {
        const on = item.id === active;
        return (
          <Link
            key={item.id}
            href={item.href}
            onClick={onChoose}
            aria-current={on ? "page" : undefined}
            data-active={on ? "true" : undefined}
            className={cn(
              "flex h-11 shrink-0 items-center gap-2.5 rounded-md px-3",
              focus,
              on ? "bg-sh-navy-700 font-semibold text-white" : "font-normal text-on-navy-muted hover:text-white",
            )}
          >
            <item.icon className="size-[18px]" strokeWidth={1.75} aria-hidden />
            <span className="flex-1">{item.label}</span>
            <AttentionNumber section={item.id} />
          </Link>
        );
      })}
      <div className="flex-1" />
      <Link
        href="/"
        target={sending ? "_blank" : undefined}
        className={cn(
          "mt-4 flex h-11 shrink-0 items-center gap-2.5 rounded-md border border-on-navy-border px-3 text-on-navy-muted hover:text-white",
          focus,
        )}
      >
        <ExternalLink className="size-[18px]" strokeWidth={1.75} aria-hidden />
        {strings.admin.viewSite}
      </Link>
    </>
  );
}

/**
 * The admin sidebar (AdminSidebar artboard), from 1024px up: a navy column that stays in view
 * while the page scrolls. The active section, taken
 * from the path, is navy-700 with white text at weight 600. The number beside «الأسئلة» is of 006;
 * those of the other sections arrive with their features.
 */
export function AdminSidebar() {
  return (
    <nav
      aria-label={strings.admin.title}
      className="sticky top-0 box-border flex min-h-dvh flex-col gap-1 bg-sh-navy-900 px-3 py-5 text-sh-ivory"
      data-testid="admin-sidebar"
    >
      <div className="px-2 pb-[18px]">
        <AdminBrand />
      </div>
      <AdminLinks />
    </nav>
  );
}

/**
 * The admin bar below 1024px (the header of the Admin artboard): «لوحة التحكم» on navy, with a menu
 * button in place of the back arrow. The menu is the sidebar's own list in a dialog that slides in
 * from the start side; Radix traps focus in it, closes it on Escape and on a tap outside, and returns
 * focus to the button.
 */
export function AdminHeader() {
  const [open, setOpen] = React.useState(false);
  return (
    <header
      className="sticky top-0 z-40 flex h-14 items-center justify-between bg-sh-navy-900 px-2 text-sh-ivory lg:hidden"
      data-testid="admin-header"
    >
      <Dialog.Root open={open} onOpenChange={setOpen}>
        <Dialog.Trigger aria-label={strings.admin.menu} className={iconButton} data-testid="admin-menu-button">
          <Menu className="size-6" strokeWidth={1.75} aria-hidden />
        </Dialog.Trigger>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-50 bg-sh-navy-900/45 data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0" />
          <Dialog.Content
            aria-describedby={undefined}
            className="fixed inset-y-0 start-0 z-50 w-[300px] max-w-[85vw] bg-sh-navy-900 text-sh-ivory shadow-lg focus:outline-none data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:duration-base data-[state=open]:duration-slow data-[state=closed]:slide-out-to-right data-[state=open]:slide-in-from-right"
            data-testid="admin-menu"
          >
            <nav aria-label={strings.admin.title} className="flex h-full flex-col gap-1 overflow-y-auto px-3 py-5">
              <div className="flex items-center justify-between pb-[18px] ps-2">
                {/* Not a heading element: h2 would set the second line in Amiri too. */}
                <Dialog.Title asChild>
                  <div>
                    <AdminBrand />
                  </div>
                </Dialog.Title>
                <Dialog.Close aria-label={strings.admin.closeMenu} className={iconButton}>
                  <X className="size-[22px]" strokeWidth={1.75} aria-hidden />
                </Dialog.Close>
              </div>
              <AdminLinks onChoose={() => setOpen(false)} />
            </nav>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
      <span className="font-display text-[22px] font-bold text-white">{strings.admin.title}</span>
      <span className="w-11 text-center text-xs text-sh-gold-300">{strings.admin.badge}</span>
    </header>
  );
}
