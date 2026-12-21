"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ExternalLink } from "lucide-react";
import { StarMark } from "@/components/brand/star-mark";
import { activeAdminItem, adminItems } from "@/components/layout/navigation";
import { useSite } from "@/components/site-provider";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The admin sidebar (AdminSidebar artboard): a navy column with the star, the sheikh's short name
 * and «لوحة التحكم», the ten sections in order, and «عرض الموقع» at the foot. The active section,
 * taken from the path, is navy-700 with white text at weight 600. Count badges arrive with their
 * features, so none is shown here.
 */
export function AdminSidebar() {
  const site = useSite();
  const pathname = usePathname() ?? "/admin";
  const active = activeAdminItem(pathname);
  const focus = "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";

  return (
    <nav
      aria-label={strings.admin.title}
      className="box-border flex flex-col gap-1 bg-sh-navy-900 px-3 py-5 text-sh-ivory lg:min-h-dvh"
      data-testid="admin-sidebar"
    >
      <div className="flex items-center gap-2.5 px-2 pb-[18px]">
        <StarMark size={24} />
        <span className="flex flex-col">
          <span className="font-display text-xl font-bold text-white">{site.sheikhShortName}</span>
          <span className="text-xs text-sh-gold-300">{strings.admin.title}</span>
        </span>
      </div>
      {adminItems.map((item) => {
        const on = item.id === active;
        return (
          <Link
            key={item.id}
            href={item.href}
            aria-current={on ? "page" : undefined}
            data-active={on ? "true" : undefined}
            className={cn(
              "flex h-11 items-center gap-2.5 rounded-md px-3 text-small",
              focus,
              on ? "bg-sh-navy-700 font-semibold text-white" : "font-normal text-on-navy-muted hover:text-white",
            )}
          >
            <item.icon className="size-[18px]" strokeWidth={1.75} aria-hidden />
            <span className="flex-1">{item.label}</span>
          </Link>
        );
      })}
      <div className="flex-1" />
      <Link
        href="/"
        className={cn(
          "mt-4 flex h-11 items-center gap-2.5 rounded-md border border-on-navy-border px-3 text-small text-on-navy-muted hover:text-white",
          focus,
        )}
      >
        <ExternalLink className="size-[18px]" strokeWidth={1.75} aria-hidden />
        {strings.admin.viewSite}
      </Link>
    </nav>
  );
}
