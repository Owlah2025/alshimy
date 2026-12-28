"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ExternalLink } from "lucide-react";
import { AttentionNumber } from "@/components/admin/attention";
import { StarMark } from "@/components/brand/star-mark";
import { activeAdminItem, adminItems, openItems } from "@/components/layout/navigation";
import { useSite } from "@/components/site-provider";
import { strings } from "@/lib/strings";
import { useSendingFilms } from "@/lib/upload/upload-provider";
import { cn } from "@/lib/utils";

const focus = "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";

/** The star, the sheikh's short name and «لوحة التحكم». */
export function AdminBrand() {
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
export function AdminLinks({ onChoose }: { onChoose?: () => void }) {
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
