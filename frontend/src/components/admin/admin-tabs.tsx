"use client";

import Link from "next/link";
import { cn } from "@/lib/utils";

/** The tabs of the AdminSettings artboard, as links: each tab has its own address. */
export function AdminTabs({
  label,
  tabs,
  onNavigate,
  dense = false,
}: {
  label: string;
  /** `count` is what the tab holds. */
  tabs: { href: string; label: string; active: boolean; count?: number }[];
  /** Takes over the move, to ask first about unsaved changes. */
  onNavigate?: (href: string) => void;
  /** Closer together on a phone, for five tabs in one row. */
  dense?: boolean;
}) {
  return (
    <nav aria-label={label} className="mt-[18px] flex flex-wrap gap-1 border-b border-border">
      {tabs.map((tab) => (
        <Link
          key={tab.href}
          href={tab.href}
          aria-current={tab.active ? "page" : undefined}
          onClick={(event) => {
            if (!onNavigate || event.metaKey || event.ctrlKey || event.shiftKey) return;
            event.preventDefault();
            onNavigate(tab.href);
          }}
          className={cn(
            "-mb-px inline-flex h-11 items-center gap-1.5 border-b-2 text-[15px] font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
            dense ? "px-[11px] sm:px-4" : "px-4",
            tab.active ? "border-primary text-heading" : "border-transparent text-muted-foreground hover:text-foreground",
          )}
        >
          {tab.label}
          {tab.count ? <span className="text-xs font-semibold text-muted-foreground">{tab.count}</span> : null}
        </Link>
      ))}
    </nav>
  );
}
