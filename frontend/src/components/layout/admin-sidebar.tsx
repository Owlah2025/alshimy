"use client";

import * as React from "react";
import { Menu } from "lucide-react";
import { onDemand } from "@/components/common/on-demand";
import { AdminBrand, AdminLinks } from "@/components/layout/admin-links";
import { strings } from "@/lib/strings";

const AdminMenu = onDemand(() => import("./admin-menu").then((file) => file.AdminMenu));

/**
 * The admin sidebar (AdminSidebar artboard), from 1024px up: a navy column that stays in view
 * while the page scrolls, and scrolls by itself on a window that is too low for it. The active section, taken
 * from the path, is navy-700 with white text at weight 600. The number beside «الأسئلة» is of 006;
 * those of the other sections arrive with their features.
 */
export function AdminSidebar() {
  return (
    <nav
      aria-label={strings.admin.title}
      className="sticky top-0 box-border flex h-dvh flex-col gap-1 overflow-y-auto bg-sh-navy-900 px-3 py-5 text-sh-ivory"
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
 * button in place of the back arrow. The menu is `admin-menu.tsx`, which comes after the page.
 */
export function AdminHeader() {
  const [open, setOpen] = React.useState(false);
  const button = React.useRef<HTMLButtonElement>(null);
  return (
    <header
      className="sticky top-0 z-40 flex h-14 items-center justify-between bg-sh-navy-900 px-2 text-sh-ivory lg:hidden"
      data-testid="admin-header"
    >
      <button
        ref={button}
        type="button"
        aria-label={strings.admin.menu}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(true)}
        className="flex size-11 items-center justify-center rounded-md text-sh-ivory focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300"
        data-testid="admin-menu-button"
      >
        <Menu className="size-6" strokeWidth={1.75} aria-hidden />
      </button>
      <AdminMenu open={open} onOpenChange={setOpen} button={button} />
      <span className="font-display text-[22px] font-bold text-white">{strings.admin.title}</span>
      <span className="w-11 text-center text-xs text-sh-gold-300">{strings.admin.badge}</span>
    </header>
  );
}
